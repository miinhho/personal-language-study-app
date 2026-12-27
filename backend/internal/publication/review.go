package publication

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// PendingReview returns the exact staged JSON, or an empty string when none exists.
func PendingReview(ctx context.Context, db *sql.DB, lang string) (string, error) {
	if !studyLanguage(lang) {
		return "", errors.New("invalid review language")
	}
	var payload string
	err := db.QueryRowContext(ctx, "SELECT payload FROM pending_reviews WHERE lang=?", lang).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return payload, err
}

// ReplaceReview stages a draft or replaces the exact previous checkpoint under a live lease.
func ReplaceReview(ctx context.Context, db *sql.DB, lang, owner, previous, payload string) error {
	return replaceReview(ctx, db, lang, "", owner, previous, payload, 0)
}

// ChargeReview commits the call reservation and its manuscript checkpoint
// together before sending a request. A failed request still spends the call.
func ChargeReview(ctx context.Context, db *sql.DB, lang, day, owner, previous, payload string, limit int) error {
	var job struct {
		Day string `json:"day"`
	}
	if day == "" || json.Unmarshal([]byte(payload), &job) != nil || job.Day != day {
		return errors.New("review does not match budget day")
	}
	return replaceReview(ctx, db, lang, day, owner, previous, payload, limit)
}

func replaceReview(ctx context.Context, db *sql.DB, lang, day, owner, previous, payload string, limit int) error {
	if !studyLanguage(lang) || owner == "" || !json.Valid([]byte(payload)) {
		return errors.New("invalid review language, owner or JSON payload")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := lockReviewLease(ctx, tx, lang, owner); err != nil {
		return err
	}
	if previous != "" {
		if err := removeReview(ctx, tx, lang, previous); err != nil {
			return err
		}
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO pending_reviews(lang,payload) VALUES(?,?)
        ON CONFLICT(lang) DO NOTHING`, lang, payload)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return errors.New("review already pending")
	}
	if day != "" {
		if err := claimDailyCall(ctx, tx, lang, day, limit); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func removeReview(ctx context.Context, tx *sql.Tx, lang, payload string) error {
	var deleted string
	err := tx.QueryRowContext(ctx, `DELETE FROM pending_reviews WHERE lang=? AND payload=? RETURNING lang`,
		lang, payload).Scan(&deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("pending review does not match")
	}
	return err
}
