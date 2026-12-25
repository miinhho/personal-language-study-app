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
	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"google.golang.org/api/fcm/v1"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"
)

type relay struct {
	db            *sql.DB
	user          *firestore.DocumentRef
	notifyProject string
}

func connect(ctx context.Context, db *sql.DB, project, uid string) (relay, func() error, error) {
	if project == "" || uid == "" || strings.ContainsAny(uid, "/") {
		return relay{}, nil, errors.New("project and owner UID required")
	}
	address := os.Getenv("FIRESTORE_EMULATOR_HOST")
	if address != "" || strings.HasPrefix(project, "demo-") {
		host, port, err := net.SplitHostPort(address)
		if err != nil || port == "" || !strings.HasPrefix(project, "demo-") || !(host == "localhost" || net.ParseIP(host).IsLoopback()) {
			return relay{}, nil, errors.New("local sync requires both a demo- project and a loopback FIRESTORE_EMULATOR_HOST")
		}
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
	var failures error
	for {
		doc, err := docs.Next()
		if err == iterator.Done {
			return failures
		}
		if err != nil {
			return errors.Join(failures, err)
		}
		if err := r.receive(ctx, doc); err != nil {
			failures = errors.Join(failures, fmt.Errorf("receive %s: %w", doc.Ref.ID, err))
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
	return errors.Join(r.pull(ctx), r.send(ctx, true), r.prune(ctx, time.Now().Add(-7*24*time.Hour)))
}

func (r relay) prune(ctx context.Context, before time.Time) error {
	for _, name := range []string{"events", "practices"} {
		docs := r.user.Collection(name).Where("acked", "==", true).Documents(ctx)
		defer docs.Stop()
		for {
			doc, err := docs.Next()
			if err == iterator.Done {
				break
			}
			if err != nil {
				return err
			}
			if !doc.UpdateTime.Before(before) {
				continue
			}
			msg, ok := readEnvelope(doc.Data())
			if !ok || !msg.Acked {
				continue
			}
			// Never remove the sole ACK while this PC was offline.
			var known bool
			query := "SELECT EXISTS(SELECT 1 FROM events WHERE id=? AND payload=?)"
			if name == "practices" {
				query = "SELECT EXISTS(SELECT 1 FROM outbox WHERE id=? AND payload=? AND acked_at IS NOT NULL)"
			}
			if err := r.db.QueryRowContext(ctx, query, doc.Ref.ID, msg.Payload).Scan(&known); err != nil {
				return err
			}
			if known {
				if _, err := doc.Ref.Delete(ctx, firestore.LastUpdateTime(doc.UpdateTime)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (r relay) listen(ctx context.Context) error {
	snapshots := r.pending().Snapshots(ctx)
	defer snapshots.Stop()
	for {
		snapshot, err := snapshots.Next()
		if err != nil {
			return err
		}
		var failures error
		for _, change := range snapshot.Changes {
			if change.Kind == firestore.DocumentRemoved {
				continue
			}
			if err := r.receive(ctx, change.Doc); err != nil {
				// Reopening for the same immutable, invalid document would
				// repeatedly read it and delay all subsequent events.
				if errors.Is(err, database.ErrInvalidEvent) {
					slog.Warn("leaving event unacknowledged", "id", change.Doc.Ref.ID, "error", err)
					continue
				}
				failures = errors.Join(failures, fmt.Errorf("receive %s: %w", change.Doc.Ref.ID, err))
			}
		}
		// Reopening the query includes any records whose ACK failed, even
		// if nothing else is written by the phone.
		if failures != nil {
			return failures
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
	var cleanup time.Time
	for {
		pass, cancel := context.WithTimeout(ctx, time.Minute)
		if err := r.send(pass, false); err != nil && ctx.Err() == nil {
			slog.Warn("retrying practice delivery", "error", err)
		}
		if time.Now().After(cleanup) {
			if err := r.prune(pass, time.Now().Add(-7*24*time.Hour)); err != nil && ctx.Err() == nil {
				slog.Warn("cleaning up acknowledged deliveries", "error", err)
			} else {
				cleanup = time.Now().Add(24 * time.Hour)
			}
		}
		cancel()
		select {
		case <-ctx.Done():
			<-done
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
