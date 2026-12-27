package publication

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

var (
	ErrRestored = errors.New("generation paused after restore; compare both settings with -check, then use -resume-generation")
	ErrDeferred = errors.New("generation confirmed after restore but deferred")
)

// GenerationReady guards both new plans and restored, partially written ones.
// Retain the cutoff after resumption so rolling the clock back cannot reopen one.
func GenerationReady(ctx context.Context, db *sql.DB, day string) error {
	var after sql.NullString
	err := db.QueryRowContext(ctx, "SELECT resume_after FROM generation_recovery WHERE singleton=1").Scan(&after)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !after.Valid {
		return ErrRestored
	}
	if _, err := time.Parse(time.DateOnly, after.String); err != nil {
		return err
	}
	if day <= after.String {
		return fmt.Errorf("%w until after %s", ErrDeferred, after.String)
	}
	return nil
}

// Settings reports the policy frozen for this day (or eligible for planning)
// alongside the latest values received from the device.
func Settings(ctx context.Context, db *sql.DB, lang, day string) (today, latest wire.Generation, changed string, err error) {
	plan, err := readPlan(ctx, db, lang, day)
	if err != nil {
		return
	}
	if plan != nil && plan.Assignments != nil {
		today = wire.Generation{Daily: plan.Daily, UnreadLimit: plan.UnreadLimit}
	} else if today, _, err = readSettings(ctx, db, lang, day); err != nil {
		return
	}
	latest, changed, err = readSettings(ctx, db, lang, "")
	return
}

// ResumeGeneration compares both settings and arms the next fresh day in one
// transaction. It never runs old assignments or mutates the learner's settings.
func ResumeGeneration(ctx context.Context, db *sql.DB, day string, en, ja wire.Generation) (string, error) {
	if _, err := time.Parse(time.DateOnly, day); err != nil {
		return "", err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var lastPlan string
	if err := tx.QueryRowContext(ctx, "SELECT coalesce(max(day),'') FROM daily_plans").Scan(&lastPlan); err != nil {
		return "", err
	}
	after := max(day, lastPlan)
	for lang, expected := range map[string]wire.Generation{"en": en, "ja": ja} {
		current, changed, err := readSettings(ctx, tx, lang, "")
		if err != nil {
			return "", err
		}
		if expected != current {
			return "", fmt.Errorf("%s settings mismatch; sync the device and run -check again", lang)
		}
		after = max(after, changed)
	}
	result, err := tx.ExecContext(ctx, "UPDATE generation_recovery SET resume_after=? WHERE singleton=1 AND resume_after IS NULL", after)
	if err != nil {
		return "", err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return "", err
	}
	if n != 1 {
		return "", errors.New("this database is not awaiting generation confirmation")
	}
	return after, tx.Commit()
}
