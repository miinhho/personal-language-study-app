package relay

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type envelope struct {
	Version int    `firestore:"version"`
	Payload string `firestore:"payload"`
	Acked   bool   `firestore:"acked"`
}

// DataTo coerces 1.0 to an integer and defaults a missing acked to false.
// Match the mobile reader's field types before accepting or pruning a document.
func readEnvelope(fields map[string]any) (envelope, bool) {
	payload, _ := fields["payload"].(string)
	acked, ok := fields["acked"].(bool)
	if fields["version"] != int64(wire.Version) || payload == "" || !ok {
		return envelope{}, false
	}
	return envelope{Version: wire.Version, Payload: payload, Acked: acked}, true
}

func (r relay) receive(ctx context.Context, doc *firestore.DocumentSnapshot) error {
	msg, ok := readEnvelope(doc.Data())
	if !ok || msg.Acked {
		return fmt.Errorf("%w: invalid envelope", database.ErrInvalidEvent)
	}
	event, err := wire.DecodeEvent([]byte(msg.Payload))
	if err != nil || event.ID != doc.Ref.ID {
		return fmt.Errorf("%w: invalid payload or document ID", database.ErrInvalidEvent)
	}
	if err := database.ValidateEvent(ctx, r.db, event); err != nil {
		if errors.Is(err, database.ErrInvalidEvent) {
			return database.ErrInvalidEvent
		}
		return err
	}
	if err := storeEvent(ctx, r.db, event.ID, msg.Payload); err != nil {
		return err
	}

	// A crash here leaves an unacknowledged event. The same ID and bytes
	// can be replayed safely, including after a failed ACK response.
	ack, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	_, err = doc.Ref.Update(ack, []firestore.Update{{Path: "acked", Value: true}}, firestore.LastUpdateTime(doc.UpdateTime))
	return err
}

func storeEvent(ctx context.Context, db *sql.DB, id, payload string) error {
	res, err := db.ExecContext(ctx, `INSERT INTO events(id,payload,received_at) VALUES(?,?,?) ON CONFLICT(id) DO NOTHING`,
		id, payload, time.Now().UnixMilli())
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil || rows == 1 {
		return err
	}
	var previous string
	if err := db.QueryRowContext(ctx, "SELECT payload FROM events WHERE id=?", id).Scan(&previous); err != nil {
		return err
	}
	if previous != payload {
		return fmt.Errorf("%w: ID reused with different payload", database.ErrInvalidEvent)
	}
	return nil
}

type delivery int

const (
	waiting delivery = iota
	created
	confirmed
)

func (r relay) publish(ctx context.Context, id, payload string) (delivery, error) {
	// Keep time for the parent to persist backoff even when an RPC stalls.
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var p wire.Practice
	if json.Unmarshal([]byte(payload), &p) != nil || p.ID != id || p.Validate() != nil {
		return waiting, errors.New("invalid practice in outbox")
	}
	ref := r.user.Collection("practices").Doc(id)
	doc, err := ref.Get(ctx)
	if status.Code(err) == codes.NotFound {
		// Create never resets a concurrent ACK. A concurrent creation will
		// be reconciled on the next attempt.
		_, err := ref.Create(ctx, envelope{Version: wire.Version, Payload: payload})
		return created, err
	}
	if err != nil {
		return waiting, err
	}
	msg, ok := readEnvelope(doc.Data())
	if !ok {
		return waiting, errors.New("invalid practice envelope")
	}
	if msg.Payload != payload {
		return waiting, errors.New("practice ID reused with different content")
	}
	if msg.Acked {
		return confirmed, nil
	}
	return waiting, nil
}

// Read one row at a time so the only SQLite connection is free during RPCs.
// An explicit Sync ignores backoff and retries pending records immediately.
func (r relay) send(ctx context.Context, manual bool) error {
	var last string
	var firstFailure error
	var published bool
	cutoff := time.Now().UnixMilli()
	for n := 0; manual || n < batchSize; n++ {
		var id, payload string
		var attempts int
		// The unsent index finds due work in order. Every attempted row moves
		// past this fixed cutoff, so neither a broken record nor a stream of
		// fresh imports can force an unbounded pass.
		var row *sql.Row
		if manual {
			row = r.db.QueryRowContext(ctx, `SELECT id,payload,attempts FROM outbox
				WHERE acked_at IS NULL AND id>? ORDER BY id LIMIT 1`, last)
		} else {
			row = r.db.QueryRowContext(ctx, `SELECT id,payload,attempts FROM outbox
				WHERE acked_at IS NULL AND next_attempt<=? ORDER BY next_attempt LIMIT 1`, cutoff)
		}
		err := row.Scan(&id, &payload, &attempts)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return err
		}
		last = id
		state, sendErr := r.publish(ctx, id, payload)
		if sendErr != nil {
			if firstFailure == nil {
				firstFailure = fmt.Errorf("publish %s: %w", id, sendErr)
			}
		} else if state == created {
			published = true
		}
		now := time.Now()
		delay := 30 * time.Second << min(attempts, 6)
		_, err = r.db.ExecContext(ctx, `UPDATE outbox SET attempts=attempts+1,next_attempt=?,
			acked_at=CASE WHEN ? THEN ? END WHERE id=? AND acked_at IS NULL`,
			now.Add(delay).UnixMilli(), state == confirmed, now.UnixMilli(), id)
		if err != nil {
			return err
		}
	}
	if published && r.notifyProject != "" {
		if err := notify(ctx, r.notifyProject); err != nil {
			slog.Warn("FCM hint failed; client will retry on schedule", "error", err)
		}
	}
	return firstFailure
}
