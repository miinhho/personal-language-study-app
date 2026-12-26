package database

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Reserve a single request without holding a transaction over model I/O.
// Allow seventeen three-minute adapter turns, including partial annotation
// review retries, plus time for validation and publication.
const refillLeaseDuration = 55 * time.Minute

func ReserveGeneration(ctx context.Context, db *sql.DB, lang, owner string, target int) (bool, error) {
	now := time.Now()
	res, err := db.ExecContext(ctx, `INSERT INTO refill_leases(lang,owner,expires_at) VALUES(?,?,?)
        ON CONFLICT(lang) DO UPDATE SET owner=excluded.owner,expires_at=excluded.expires_at
        WHERE refill_leases.expires_at <= ?`, lang, owner, now.Add(refillLeaseDuration).UnixMilli(), now.UnixMilli())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if n == 0 {
		return false, fmt.Errorf("refill already in progress for %s", lang)
	}
	// An import or another scheduler may have filled demand before acquisition.
	stock, err := Unread(ctx, db, lang)
	return stock < target, err
}

// SaveUniqueGeneratedBatch normally consumes the reservation. On cancellation or failure
// release only this caller's lease so another pass can retry immediately.
func ReleaseGeneration(ctx context.Context, db *sql.DB, lang, owner string) error {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_, err := db.ExecContext(cleanup, "DELETE FROM refill_leases WHERE lang=? AND owner=?", lang, owner)
	return err
}
