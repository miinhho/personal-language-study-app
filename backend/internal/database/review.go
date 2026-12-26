package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func reviewLanguage(lang string) bool { return lang == "en" || lang == "ja" }

// PendingReview returns the exact staged JSON, or an empty string when none exists.
func PendingReview(ctx context.Context, db *sql.DB, lang string) (string, error) {
	if !reviewLanguage(lang) {
		return "", errors.New("invalid review language")
	}
	var payload string
	err := db.QueryRowContext(ctx, "SELECT payload FROM pending_reviews WHERE lang=?", lang).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return payload, err
}

// StageReview records a generated group without consuming its current lease.
// An existing group must be reviewed before a replacement can be staged.
func StageReview(ctx context.Context, db *sql.DB, lang, owner, payload string) error {
	if !reviewLanguage(lang) || owner == "" || !json.Valid([]byte(payload)) {
		return errors.New("invalid review language, owner or JSON payload")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Acquire the writer lock before checking the clock, so a blocked writer
	// cannot stage a group after its lease expires.
	var expires int64
	err = tx.QueryRowContext(ctx, `UPDATE refill_leases SET expires_at=expires_at
        WHERE lang=? AND owner=? RETURNING expires_at`, lang, owner).Scan(&expires)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && expires <= time.Now().UnixMilli()) {
		return errors.New("refill reservation expired")
	}
	if err != nil {
		return err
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
	return tx.Commit()
}

// FinishReview consumes only the exact staged group under a live lease. It
// publishes accepted unique practices up to the current demand, even if the
// target changed while review was in progress. An empty subset rejects all.
func FinishReview(ctx context.Context, db *sql.DB, lang, owner, payload string, accepted []wire.Practice, target int) (int, error) {
	if !reviewLanguage(lang) || owner == "" || target <= 0 || !json.Valid([]byte(payload)) {
		return 0, errors.New("invalid review reservation, target or payload")
	}
	for _, p := range accepted {
		if p.Lang != lang {
			return 0, errors.New("mixed languages in review")
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var deleted string
	err = tx.QueryRowContext(ctx, `DELETE FROM pending_reviews WHERE lang=? AND payload=? RETURNING lang`,
		lang, payload).Scan(&deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errors.New("pending review does not match")
	}
	if err != nil {
		return 0, err
	}
	saved, err := saveBatch(ctx, tx, accepted, lang, owner, target)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return saved, nil
}
