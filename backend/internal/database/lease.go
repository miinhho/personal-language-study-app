package database

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Reserve a single request without holding a transaction over model I/O.
// Allow four three-minute adapter turns plus time for validation and publication.
const refillLeaseDuration = 16 * time.Minute

func ReserveGeneration(ctx context.Context, db *sql.DB, lang, owner string, target int) (bool, error) {
	if err := AcquireGeneration(ctx, db, lang, owner); err != nil {
		return false, err
	}
	stock, err := Unread(ctx, db, lang)
	return stock < target, err
}

// AcquireGeneration serializes planning and individual publications per language.
func AcquireGeneration(ctx context.Context, db *sql.DB, lang, owner string) error {
	now := time.Now()
	res, err := db.ExecContext(ctx, `INSERT INTO refill_leases(lang,owner,expires_at) VALUES(?,?,?)
        ON CONFLICT(lang) DO UPDATE SET owner=excluded.owner,expires_at=excluded.expires_at
        WHERE refill_leases.expires_at <= ?`, lang, owner, now.Add(refillLeaseDuration).UnixMilli(), now.UnixMilli())
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("refill already in progress for %s", lang)
	}
	return nil
}

// SaveUniqueGeneratedBatch normally consumes the reservation. On cancellation or failure
// release only this caller's lease so another pass can retry immediately.
func ReleaseGeneration(ctx context.Context, db *sql.DB, lang, owner string) error {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_, err := db.ExecContext(cleanup, "DELETE FROM refill_leases WHERE lang=? AND owner=?", lang, owner)
	return err
}
