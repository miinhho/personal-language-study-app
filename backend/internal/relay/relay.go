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
	"time"

	"cloud.google.com/go/firestore"
	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
	"google.golang.org/api/fcm/v1"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"
)

const batchSize = 64
const ackRetention = 7 * 24 * time.Hour

type relay struct {
	db            *sql.DB
	user          *firestore.DocumentRef
	notifyProject string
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
	r := relay{db: db, user: client.Collection("users").Doc(uid)}
	if address == "" && os.Getenv("STUDY_FCM") == "1" {
		r.notifyProject = project
	}
	return r, client.Close, nil
}

// A topic is public. Only a constant wake-up hint is safe here.
func notify(ctx context.Context, project string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	service, err := fcm.NewService(ctx, option.WithScopes(fcm.FirebaseMessagingScope))
	if err != nil {
		return err
	}
	return sendHint(ctx, service, project)
}

func sendHint(ctx context.Context, service *fcm.Service, project string) error {
	_, err := service.Projects.Messages.Send("projects/"+project, &fcm.SendMessageRequest{
		Message: &fcm.Message{
			Topic:   "sync",
			Data:    map[string]string{"sync": "1"},
			Android: &fcm.AndroidConfig{CollapseKey: "sync"},
		},
	}).Context(ctx).Do()
	return err
}

func (r relay) pending() firestore.Query {
	return r.user.Collection("events").Where("acked", "==", false)
}

func (r relay) pull(ctx context.Context) error {
	docs := r.pending().Documents(ctx)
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
		if err := r.receive(ctx, doc); err != nil {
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
	incoming := make(chan error, 1)
	go func() { incoming <- r.pull(ctx) }()
	outgoing := r.send(ctx, true)
	return errors.Join(<-incoming, outgoing, r.prune(ctx, time.Now().Add(-ackRetention)))
}

func (r relay) prune(ctx context.Context, before time.Time) error {
	for _, name := range []string{"events", "practices"} {
		var after string
		for {
			next, err := r.prunePage(ctx, name, before, after)
			if err != nil {
				return err
			}
			if next == "" {
				break
			}
			after = next
		}
	}
	return nil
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
		msg, ok := readEnvelope(doc.Data())
		if doc.UpdateTime.Before(before) && ok && msg.Acked {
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

func (r relay) maintain(ctx context.Context, cursors map[string]cleanup, now time.Time) {
	for _, name := range []string{"events", "practices"} {
		c := cursors[name]
		if now.Before(c.due) {
			continue
		}
		next, err := r.prunePage(ctx, name, now.Add(-ackRetention), c.after)
		c.after = next
		if err != nil {
			if ctx.Err() == nil {
				slog.Warn("cleaning up acknowledged deliveries", "collection", name, "error", err)
			}
		} else if next == "" {
			c.due = now.Add(24 * time.Hour)
		}
		cursors[name] = c
	}
}

func (r relay) listen(ctx context.Context) error {
	// A snapshot materializes the entire initial result. Stream any offline
	// backlog first. The snapshot then covers writes racing with that drain.
	if err := r.pull(ctx); err != nil && !errors.Is(err, delivery.ErrInvalidEvent) {
		return err
	}
	snapshots := r.pending().Snapshots(ctx)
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
			if err := r.receive(ctx, change.Doc); err != nil {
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

// Run listens for incoming mobile events while independently flushing the
// SQLite outbox, so an interruption in one direction cannot block the other.
func Run(ctx context.Context, db *sql.DB, project, uid string) error {
	r, closeClient, err := connect(ctx, db, project, uid)
	if err != nil {
		return err
	}
	defer closeClient()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for delay := time.Second; ctx.Err() == nil; delay = min(delay*2, time.Minute) {
			start := time.Now()
			if err := r.listen(ctx); err != nil && ctx.Err() == nil {
				slog.Warn("reconnecting event subscription", "error", err)
			}
			if time.Since(start) > time.Minute {
				delay = time.Second
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
		}
	}()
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
		r.maintain(pruning, cursors, time.Now())
		stop()
		select {
		case <-ctx.Done():
			<-done
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
