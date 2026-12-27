package publication

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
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

// StageReview records a generated draft without consuming its current lease.
func StageReview(ctx context.Context, db *sql.DB, lang, owner, payload string) error {
	return ReplaceReview(ctx, db, lang, owner, "", payload)
}

// ReplaceReview replaces the exact pending draft under the same lease.
func ReplaceReview(ctx context.Context, db *sql.DB, lang, owner, previous, payload string) error {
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
	return tx.Commit()
}

// FinishReview consumes only the exact staged group under a live lease. It
// publishes accepted unique practices up to the current demand, even if the
// target changed while review was in progress. An empty subset rejects all.
func FinishReview(ctx context.Context, db *sql.DB, lang, owner, payload string, accepted []wire.Practice, target int) (int, error) {
	return finishReview(ctx, db, lang, owner, payload, accepted, target, nil)
}

type scenePublication struct {
	saved      []wire.Practice
	runID      string
	byPractice map[string]string
}

// FinishReviewWithScenes records each saved practice's structured scene in the
// same transaction. Skipped duplicates and excess practices leave no scene.
func FinishReviewWithScenes(ctx context.Context, db *sql.DB, lang, owner, payload string, accepted []wire.Practice, target int, runID string, scenes map[string]string) ([]wire.Practice, error) {
	if runID == "" || len(runID) > 128 {
		return nil, errors.New("invalid publication run")
	}
	publication := &scenePublication{runID: runID, byPractice: scenes}
	if _, err := finishReview(ctx, db, lang, owner, payload, accepted, target, publication); err != nil {
		return nil, err
	}
	return publication.saved, nil
}

func finishReview(ctx context.Context, db *sql.DB, lang, owner, payload string, accepted []wire.Practice, target int, scenes *scenePublication) (int, error) {
	if !studyLanguage(lang) || owner == "" || target <= 0 || !json.Valid([]byte(payload)) {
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
	if err := removeReview(ctx, tx, lang, payload); err != nil {
		return 0, err
	}
	saved, err := saveBatch(ctx, tx, accepted, lang, owner, target, scenes)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return saved, nil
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

func lockReviewLease(ctx context.Context, tx *sql.Tx, lang, owner string) error {
	// Acquire the writer lock before checking the clock, so a blocked writer
	// cannot stage a group after its lease expires.
	var expires int64
	err := tx.QueryRowContext(ctx, `UPDATE refill_leases SET expires_at=expires_at
        WHERE lang=? AND owner=? RETURNING expires_at`, lang, owner).Scan(&expires)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && expires <= time.Now().UnixMilli()) {
		return errors.New("refill reservation expired")
	}
	if err != nil {
		return err
	}
	// Only a live owner can renew. The extension commits with the draft
	// transition, so stale payloads and failed writes cannot extend the lease.
	_, err = tx.ExecContext(ctx, "UPDATE refill_leases SET expires_at=? WHERE lang=? AND owner=?", time.Now().Add(refillLeaseDuration).UnixMilli(), lang, owner)
	return err
}
