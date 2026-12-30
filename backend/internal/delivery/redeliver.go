package delivery

import (
	"context"
	"database/sql"
	"errors"

	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
)

// AcknowledgedPractice is an immutable outbox entry eligible for explicit recovery.
type AcknowledgedPractice struct {
	ID, Payload string
	AckedAt     int64
}

// NextUnreadAcknowledged returns one entry at a time so no SQLite connection is
// held across a remote call. It uses the same opening evidence as learner.Unread.
func NextUnreadAcknowledged(ctx context.Context, db *sql.DB, after string) (*AcknowledgedPractice, error) {
	var p AcknowledgedPractice
	err := db.QueryRowContext(ctx, `SELECT o.id,o.payload,o.acked_at FROM outbox o
		JOIN practices p ON p.id=o.id WHERE o.acked_at IS NOT NULL AND o.id>? AND `+
		learner.UnopenedPredicate+` ORDER BY o.id LIMIT 1`, after).Scan(&p.ID, &p.Payload, &p.AckedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// RequeueAcknowledged only clears the exact observed ACK while the practice is
// still unread. Normal delivery must confirm the remote ACK again.
func RequeueAcknowledged(ctx context.Context, db interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, p AcknowledgedPractice) (bool, error) {
	result, err := db.ExecContext(ctx, `UPDATE outbox SET acked_at=NULL,attempts=0,next_attempt=0
		WHERE id=? AND payload=? AND acked_at=? AND EXISTS(SELECT 1 FROM practices p
		WHERE p.id=outbox.id AND `+learner.UnopenedPredicate+`)`, p.ID, p.Payload, p.AckedAt)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}
