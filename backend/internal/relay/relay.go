// Package relay moves immutable records between the PC database and Firestore.
package relay

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
	"google.golang.org/api/iterator"
)

const batchSize = 64
const transferPartBytes = 256 * 1024
const ackRetention = 7 * 24 * time.Hour

type relay struct {
	db            *sql.DB
	client        *firestore.Client
	user          *firestore.DocumentRef
	notifyProject string
	downlinkWake  chan struct{}
}

func connect(ctx context.Context, db *sql.DB, project, uid string) (relay, func() error, error) {
	if project == "" || uid == "" || strings.TrimSpace(project) != project || strings.TrimSpace(uid) != uid ||
		strings.ContainsAny(project, "/*") || strings.Contains(uid, "/") {
		return relay{}, nil, errors.New("project and owner UID required")
	}
	address := os.Getenv("FIRESTORE_EMULATOR_HOST")
	if address != "" || strings.HasPrefix(project, "demo-") {
		host, port, err := net.SplitHostPort(address)
		if err != nil || port == "" || !strings.HasPrefix(project, "demo-") || !(host == "localhost" || net.ParseIP(host).IsLoopback()) {
			return relay{}, nil, errors.New("local sync requires both a demo- project and a loopback FIRESTORE_EMULATOR_HOST")
		}
	}
	if err := bindTarget(ctx, db, project, uid); err != nil {
		return relay{}, nil, err
	}
	client, err := firestore.NewClient(ctx, project)
	if err != nil {
		return relay{}, nil, err
	}
	r := relay{db: db, client: client, user: client.Collection("users").Doc(uid)}
	if hintsEnabled(project) {
		r.notifyProject = project
		slog.Info("FCM sync hints enabled")
	}
	return r, client.Close, nil
}

func (r relay) pending() firestore.Query {
	return r.user.Collection("events").Where("acked", "==", false)
}

func (r relay) pull(ctx context.Context) error {
	legacy := pullQueue(ctx, r.pending(), r.receive)
	if legacy != nil && !errors.Is(legacy, delivery.ErrInvalidEvent) {
		return legacy
	}
	pending := r.user.Collection(uplinkCollection).Where("acked", "==", false)
	err := pullQueue(ctx, pending, r.batchReceiver())
	if err != nil && !errors.Is(err, delivery.ErrInvalidEvent) {
		return err
	}
	if err := delivery.CheckBatchGaps(ctx, r.db); err != nil {
		return err
	}
	if err != nil {
		// A rejected batch can contain the last settings update even if
		// there is no later batch proving that a sequence number is missing.
		return fmt.Errorf("%w: rejected uplink batch: %v", delivery.ErrIncompleteRestore, err)
	}
	return legacy
}

func pullQueue(ctx context.Context, q firestore.Query, receive func(context.Context, *firestore.DocumentSnapshot) error) error {
	docs := q.Documents(ctx)
	defer docs.Stop()
	var rejected error
	for {
		doc, err := docs.Next()
		if err == iterator.Done {
			return rejected
		}
		if err != nil {
			return err
		}
		if err := receive(ctx, doc); err != nil {
			if !errors.Is(err, delivery.ErrInvalidEvent) {
				return fmt.Errorf("receive %s: %w", doc.Ref.ID, err)
			}
			if rejected == nil {
				rejected = fmt.Errorf("receive %s: %w", doc.Ref.ID, err)
			}
		}
	}
}

// Sync performs a complete manual reconciliation, including failed attempts.
func Sync(ctx context.Context, db *sql.DB, project, uid string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	r, closeClient, err := connect(ctx, db, project, uid)
	if err != nil {
		return err
	}
	defer closeClient()
	// Manual-only installations also need a way to activate batch delivery.
	if err := r.advertise(ctx); err != nil {
		return err
	}
	incoming := make(chan error, 1)
	go func() {
		// Read requests before draining events, so a later request cannot
		// receive an earlier snapshot.
		requests, err := r.user.Collection("restores").Documents(ctx).GetAll()
		pullErr := r.pull(ctx)
		for _, doc := range requests {
			err = errors.Join(err, r.restore(ctx, doc, func() error { return pullErr }))
		}
		incoming <- errors.Join(pullErr, err)
	}()
	outgoing := r.send(ctx, true)
	return errors.Join(<-incoming, outgoing, r.maintain(ctx, make(map[string]cleanup), time.Now()))
}

// The cursor advances over retained ACKs too. A large collection of recent or
// unrecognized documents must not hide older records at the end of the index.
func (r relay) prunePage(ctx context.Context, name string, before time.Time, after string) (string, error) {
	q := r.user.Collection(name).Where("acked", "==", true).OrderBy(firestore.DocumentID, firestore.Asc).Limit(batchSize)
	if after != "" {
		q = q.StartAfter(after)
	}
	docs := q.Documents(ctx)
	defer docs.Stop()
	knownLocally := delivery.HasEvent
	if name == "practices" {
		knownLocally = delivery.HasAcknowledgedPractice
	}
	for range batchSize {
		doc, err := docs.Next()
		if err == iterator.Done {
			return "", nil
		}
		if err != nil {
			return after, err
		}
		if !doc.UpdateTime.Before(before) {
			after = doc.Ref.ID
			continue
		}
		if msg, ok := readACK(name, doc.Ref.ID, doc.Data()); ok {
			// Never remove the sole ACK while this PC was offline.
			known, err := knownLocally(ctx, r.db, doc.Ref.ID, msg.Payload)
			if err != nil {
				return after, err
			}
			if known {
				if _, err := doc.Ref.Delete(ctx, firestore.LastUpdateTime(doc.UpdateTime)); err != nil {
					return after, err
				}
			}
		}
		after = doc.Ref.ID
	}
	return after, nil
}

type cleanup struct {
	after string
	due   time.Time
}

func (r relay) listen(ctx context.Context) error {
	ctx, stop := context.WithCancel(ctx)
	done := make(chan error, 2)
	go func() { done <- listenQueue(ctx, r.pending(), r.receive) }()
	go func() {
		pending := r.user.Collection(uplinkCollection).Where("acked", "==", false)
		done <- listenQueue(ctx, pending, r.batchReceiver())
	}()
	err := <-done
	stop()
	<-done
	return err
}

func listenQueue(ctx context.Context, q firestore.Query, receive func(context.Context, *firestore.DocumentSnapshot) error) error {
	snapshots := q.Snapshots(ctx)
	defer snapshots.Stop()
	for {
		snapshot, err := snapshots.Next()
		if err != nil {
			return err
		}
		for _, change := range snapshot.Changes {
			if change.Kind == firestore.DocumentRemoved {
				continue
			}
			if err := receive(ctx, change.Doc); err != nil {
				// Reopening for the same immutable, invalid document would
				// repeatedly read it and delay all subsequent events.
				if errors.Is(err, delivery.ErrInvalidEvent) {
					slog.Warn("leaving event unacknowledged", "id", change.Doc.Ref.ID, "error", err)
					continue
				}
				// Reopen to include any records whose ACK failed even if the phone
				// writes nothing else.
				return fmt.Errorf("receive %s: %w", change.Doc.Ref.ID, err)
			}
		}
	}
}

// The listener is the only writer of incoming ACKs. Interrupt its live watch
// for a requested refresh, wait for any in-flight commit, then stream the
// current backlog before allowing the caller to freeze a new daily plan.
func (r relay) subscribe(ctx context.Context, requests <-chan chan error) {
	var reply chan error
	connected := false
	advertised := false
	for delay := time.Second; ctx.Err() == nil; delay = min(delay*2, time.Minute) {
		start := time.Now()
		pass, cancel := context.WithTimeout(ctx, 2*time.Minute)
		var err error
		if !advertised {
			err = r.advertise(pass)
			advertised = err == nil
		}
		if err == nil {
			err = r.pull(pass)
		}
		cancel()
		if reply != nil {
			reply <- err
			reply = nil
		}
		if errors.Is(err, delivery.ErrInvalidEvent) || errors.Is(err, delivery.ErrIncompleteRestore) {
			// The complete stream was drained. The live listener reports
			// rejected records and leaves those documents unacknowledged.
			err = nil
		}
		if err == nil {
			if !connected {
				slog.Info("Firestore event sync ready")
				connected = true
			}
			// A snapshot materializes the entire initial result. Subscribe
			// after the drain so it only has to cover writes racing with it.
			watch, stop := context.WithCancel(ctx)
			done := make(chan error, 1)
			go func() { done <- r.listen(watch) }()
			select {
			case reply = <-requests:
				stop()
				<-done
				delay = time.Second
				continue
			case err = <-done:
				stop()
			}
		}
		if ctx.Err() != nil {
			return
		}
		connected = false
		slog.Warn("reconnecting event subscription", "error", err)
		if time.Since(start) > time.Minute {
			delay = time.Second
		}
		select {
		case <-ctx.Done():
			return
		case reply = <-requests:
		case <-time.After(delay):
		}
	}
}

// Run listens for incoming mobile events while independently flushing the
// SQLite outbox, so an interruption in one direction cannot block the other.
func Run(ctx context.Context, db *sql.DB, project, uid string) error {
	return RunWithWorker(ctx, db, project, uid, nil)
}

// RunWithWorker lets one local worker request a fresh read of pending events
// on the same connection. The worker must stop when its context is canceled.
func RunWithWorker(ctx context.Context, db *sql.DB, project, uid string, worker func(ctx context.Context, refresh func() error)) error {
	r, closeClient, err := connect(ctx, db, project, uid)
	if err != nil {
		return err
	}
	defer closeClient()
	r.downlinkWake = make(chan struct{}, 1)
	var group sync.WaitGroup
	defer group.Wait()
	requests := make(chan chan error)
	group.Go(func() { r.subscribe(ctx, requests) })
	refresh := func() error {
		reply := make(chan error, 1)
		select {
		case requests <- reply:
		case <-ctx.Done():
			return ctx.Err()
		}
		select {
		case err := <-reply:
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	group.Go(func() { r.watchRestores(ctx, refresh) })
	group.Go(func() { r.watchDownlink(ctx) })
	if worker != nil {
		group.Go(func() {
			worker(ctx, func() error {
				// A malformed event cannot block daily generation, but a
				// restore must not advertise an incomplete history.
				if err := refresh(); !errors.Is(err, delivery.ErrInvalidEvent) {
					return err
				}
				return nil
			})
		})
	}
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	cursors := make(map[string]cleanup)
	for {
		pass, cancel := context.WithTimeout(ctx, 50*time.Second)
		if err := r.send(pass, false); err != nil && ctx.Err() == nil {
			slog.Warn("retrying practice delivery", "error", err)
		}
		cancel()
		pruning, stop := context.WithTimeout(ctx, 10*time.Second)
		if err := r.maintain(pruning, cursors, time.Now()); err != nil && ctx.Err() == nil {
			slog.Warn("cleaning up acknowledged deliveries", "error", err)
		}
		stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
