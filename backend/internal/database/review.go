package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// ReviewCheckpoint returns a validated stage response only for the exact
// pending group and current lease. A changed prompt never reuses an old result.
func ReviewCheckpoint(ctx context.Context, db *sql.DB, lang, owner, payload, stage, digest string) (string, error) {
	if !validCheckpointKey(lang, owner, stage, digest) {
		return "", errors.New("invalid review checkpoint key")
	}
	var response string
	err := db.QueryRowContext(ctx, `SELECT c.response FROM review_checkpoints c
        JOIN pending_reviews p ON p.lang=c.lang JOIN refill_leases l ON l.lang=p.lang
        WHERE c.lang=? AND c.stage=? AND c.digest=? AND p.payload=? AND l.owner=? AND l.expires_at>?`,
		lang, stage, digest, payload, owner, time.Now().UnixMilli()).Scan(&response)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return response, err
}

// SaveReviewCheckpoint binds a validated response to the live lease and
// exact pending group. Deleting the group also deletes its checkpoints.
func SaveReviewCheckpoint(ctx context.Context, db *sql.DB, lang, owner, payload, stage, digest, response string) error {
	if !validCheckpointKey(lang, owner, stage, digest) || len(response) > 500_000 || !json.Valid([]byte(response)) {
		return errors.New("invalid review checkpoint")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Acquire the writer lock before checking expiry and the pending payload.
	var expires int64
	err = tx.QueryRowContext(ctx, `UPDATE refill_leases SET expires_at=expires_at
        WHERE lang=? AND owner=? RETURNING expires_at`, lang, owner).Scan(&expires)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && expires <= time.Now().UnixMilli()) {
		return errors.New("review checkpoint lease expired")
	}
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO review_checkpoints(lang,stage,digest,response)
        SELECT lang,?,?,? FROM pending_reviews WHERE lang=? AND payload=?
        ON CONFLICT(lang,stage) DO UPDATE SET digest=excluded.digest,response=excluded.response`,
		stage, digest, response, lang, payload)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return fmt.Errorf("review checkpoint does not match pending group: %v", err)
	}
	return tx.Commit()
}

func validCheckpointKey(lang, owner, stage, digest string) bool {
	switch stage {
	case "editor", "lexical", "approved", "coverage", "annotations", "listener", "annotation_review":
		return studyLanguage(lang) && owner != "" && len(digest) == 64
	default:
		return false
	}
}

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

// StageReview records a generated group without consuming its current lease.
// An existing group must be reviewed before a replacement can be staged.
func StageReview(ctx context.Context, db *sql.DB, lang, owner, payload string) error {
	return ReplaceReview(ctx, db, lang, owner, "", payload)
}

// ReplaceReview transitions a queued rewrite into a pending draft under the
// same lease. Delete+insert clears any checkpoints for the previous payload.
func ReplaceReview(ctx context.Context, db *sql.DB, lang, owner, previous, payload string) error {
	if !studyLanguage(lang) || owner == "" || !json.Valid([]byte(payload)) {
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
	next       string
}

// FinishReviewWithScenes records each saved practice's structured scene in the
// same transaction. Skipped duplicates and excess practices leave no scene.
func FinishReviewWithScenes(ctx context.Context, db *sql.DB, lang, owner, payload string, accepted []wire.Practice, target int, runID string, scenes map[string]string) ([]wire.Practice, error) {
	return FinishReviewAndStage(ctx, db, lang, owner, payload, accepted, target, runID, scenes, "")
}

// FinishReviewAndStage atomically publishes passing siblings and queues only
// the rejected slots. A concurrent import can eliminate the remaining demand.
func FinishReviewAndStage(ctx context.Context, db *sql.DB, lang, owner, payload string, accepted []wire.Practice, target int, runID string, scenes map[string]string, next string) ([]wire.Practice, error) {
	if next != "" && !json.Valid([]byte(next)) {
		return nil, errors.New("invalid rewrite payload")
	}
	if runID == "" || len(runID) > 128 {
		return nil, errors.New("invalid publication run")
	}
	publication := &scenePublication{runID: runID, byPractice: scenes, next: next}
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
	if scenes != nil && scenes.next != "" {
		var stock int
		if err := tx.QueryRowContext(ctx, unreadQuery, lang).Scan(&stock); err != nil {
			return 0, err
		}
		if stock < target {
			if _, err := tx.ExecContext(ctx, `INSERT INTO pending_reviews(lang,payload) VALUES(?,?)`, lang, scenes.next); err != nil {
				return 0, err
			}
		}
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
