package delivery

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// StoreEvent accepts a replay only if the original bytes match. Both the
// practice and the first stored event are immutable, including across retries.
func StoreEvent(ctx context.Context, db *sql.DB, id, payload string) error {
	event, err := wire.DecodeEvent([]byte(payload))
	if err != nil || event.ID != id {
		return fmt.Errorf("%w: invalid payload or document ID", ErrInvalidEvent)
	}
	if err := ValidateEvent(ctx, db, event); err != nil {
		if errors.Is(err, ErrInvalidEvent) {
			return ErrInvalidEvent
		}
		return err
	}
	// A delayed v1 document must never consume a compact sequence number.
	res, err := db.ExecContext(ctx, `INSERT INTO events(id,payload,received_at)
		SELECT ?,?,? WHERE NOT EXISTS(SELECT 1 FROM uplink_batches WHERE stream=?)
		ON CONFLICT(id) DO NOTHING`, id, payload, time.Now().UnixMilli(), event.Stream)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil || rows == 1 {
		return err
	}
	known, err := HasEvent(ctx, db, id, payload)
	if err != nil {
		return err
	}
	if !known {
		return fmt.Errorf("%w: reused event ID or batch stream", ErrInvalidEvent)
	}
	return nil
}

func HasEvent(ctx context.Context, db *sql.DB, id, payload string) (bool, error) {
	var found bool
	err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM events WHERE id=? AND payload=?)", id, payload).Scan(&found)
	return found, err
}

func HasAcknowledgedPractice(ctx context.Context, db *sql.DB, id, payload string) (bool, error) {
	var found bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM outbox
		WHERE id=? AND payload=? AND acked_at IS NOT NULL)`, id, payload).Scan(&found)
	return found, err
}

// CanPrunePractice also recognizes an old mailbox receipt whose only
// difference is the later study supplement. Never use it to confirm delivery.
func CanPrunePractice(ctx context.Context, db *sql.DB, id, payload string) (bool, error) {
	var found bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM outbox
 WHERE id=? AND acked_at IS NOT NULL AND (payload=? OR
 (json_type(payload,'$.study')='object' AND json_remove(payload,'$.study')=?)))`,
		id, payload, payload).Scan(&found)
	return found, err
}

type PendingPractice struct {
	ID, Payload string
	Attempts    int
}

// Read just one row to release SQLite's only connection before any RPC.
func pendingPractice(row *sql.Row) (*PendingPractice, error) {
	var p PendingPractice
	err := row.Scan(&p.ID, &p.Payload, &p.Attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func NextPendingPractice(ctx context.Context, db *sql.DB, after string) (*PendingPractice, error) {
	return pendingPractice(db.QueryRowContext(ctx, `SELECT id,payload,attempts FROM outbox
		WHERE acked_at IS NULL AND id>? ORDER BY id LIMIT 1`, after))
}

func NextDuePractice(ctx context.Context, db *sql.DB, cutoff time.Time) (*PendingPractice, error) {
	return pendingPractice(db.QueryRowContext(ctx, `SELECT id,payload,attempts FROM outbox
		WHERE acked_at IS NULL AND next_attempt<=? ORDER BY next_attempt LIMIT 1`, cutoff.UnixMilli()))
}

func RecordAttempt(ctx context.Context, db *sql.DB, id string, now, next time.Time, confirmed bool) error {
	_, err := db.ExecContext(ctx, `UPDATE outbox SET attempts=attempts+1,next_attempt=?,
		acked_at=CASE WHEN ? THEN ? END WHERE id=? AND acked_at IS NULL`,
		next.UnixMilli(), confirmed, now.UnixMilli(), id)
	return err
}
