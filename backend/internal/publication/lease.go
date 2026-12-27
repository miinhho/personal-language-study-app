package publication

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Checkpoints renew the lease between adapter turns. Leave room for a
// three-minute request, local validation and a contended database writer.
const generationLeaseDuration = 8 * time.Minute

// AcquireGeneration serializes planning and individual publications per language.
func AcquireGeneration(ctx context.Context, db *sql.DB, lang, owner string) error {
	if owner == "" || !studyLanguage(lang) {
		return errors.New("invalid generation language or owner")
	}
	now := time.Now()
	res, err := db.ExecContext(ctx, `INSERT INTO refill_leases(lang,owner,expires_at) VALUES(?,?,?)
        ON CONFLICT(lang) DO UPDATE SET owner=excluded.owner,expires_at=excluded.expires_at
        WHERE refill_leases.expires_at <= ?`, lang, owner, now.Add(generationLeaseDuration).UnixMilli(), now.UnixMilli())
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("generation already in progress for %s", lang)
	}
	return nil
}

// A timed-out writer cannot consume another worker's reservation.
func consumeGeneration(ctx context.Context, tx *sql.Tx, lang, owner string) error {
	var expires int64
	err := tx.QueryRowContext(ctx, "DELETE FROM refill_leases WHERE lang=? AND owner=? RETURNING expires_at", lang, owner).Scan(&expires)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && expires <= time.Now().UnixMilli()) {
		return errors.New("generation lease expired")
	}
	return err
}

// ReleaseGeneration relinquishes this worker's lease even after cancellation.
func ReleaseGeneration(ctx context.Context, db *sql.DB, lang, owner string) error {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_, err := db.ExecContext(cleanup, "DELETE FROM refill_leases WHERE lang=? AND owner=?", lang, owner)
	return err
}

func lockReviewLease(ctx context.Context, tx *sql.Tx, lang, owner string) error {
	// Acquire the writer lock before checking the clock, so a blocked writer
	// cannot stage a draft after its lease expires.
	var expires int64
	err := tx.QueryRowContext(ctx, `UPDATE refill_leases SET expires_at=expires_at
        WHERE lang=? AND owner=? RETURNING expires_at`, lang, owner).Scan(&expires)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && expires <= time.Now().UnixMilli()) {
		return errors.New("generation lease expired")
	}
	if err != nil {
		return err
	}
	// Only a live owner can renew. The extension commits with the draft
	// transition, so stale payloads and failed writes cannot extend the lease.
	_, err = tx.ExecContext(ctx, "UPDATE refill_leases SET expires_at=? WHERE lang=? AND owner=?", time.Now().Add(generationLeaseDuration).UnixMilli(), lang, owner)
	return err
}
