package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/generator"
)

const (
	maintenanceInterval = 5 * time.Minute
	maintenanceBackoff  = 30 * time.Minute
)

var errDailyCalls = errors.New("daily ACP call limit reached")
var errIncomplete = errors.New("daily publication incomplete")

// Calls are charged before invoking the adapter, including failed calls.
type callBudget struct {
	db    *sql.DB
	lang  string
	limit int
}

func (b *callBudget) take(ctx context.Context, day string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	limit := b.limit
	if limit == 0 {
		plan, err := database.DailyPlan(ctx, b.db, b.lang, day)
		if err != nil {
			return err
		}
		if plan == nil {
			return errors.New("missing publication plan")
		}
		// Scale with the initial target, never the shrinking remainder.
		limit = max(40, 12*len(plan.Assignments))
	}
	ok, err := database.ClaimDailyCallForDay(ctx, b.db, b.lang, day, limit)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w (%d)", errDailyCalls, limit)
	}
	return nil
}

func maintenanceSource(db *sql.DB, lang string, dailyCalls int, generate generator.Generate, now func() time.Time) generator.StockSource {
	budget := &callBudget{db: db, lang: lang, limit: dailyCalls}
	return generator.StockSource{Request: generate, Now: now, BeforeCall: budget.take}
}

func dailyProgress(ctx context.Context, db *sql.DB, lang string, plan *database.DayPlan) (string, error) {
	calls, err := database.DailyCallsForDay(ctx, db, lang, plan.Day)
	if err != nil {
		return "", err
	}
	planned := len(plan.Assignments)
	return fmt.Sprintf("%s daily for %s: %d/%d published, %d remaining, ACP calls=%d",
		plan.Day, lang, plan.Published, planned, planned-plan.Published, calls), nil
}

// Running out of capacity, crossing midnight or exhausting a call budget
// cannot turn an incomplete publication target into a successful command.
func dailyPass(ctx context.Context, db *sql.DB, lexicon, lang string, source generator.StockSource) error {
	now := time.Now
	if source.Now != nil {
		now = source.Now
	}
	instant := now()
	day := instant.Format(time.DateOnly)
	err := publishDay(ctx, db, lexicon, lang, source, instant)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	plan, readErr := database.DailyPlan(ctx, db, lang, day)
	if readErr != nil {
		return errors.Join(err, readErr)
	}
	if plan == nil {
		if err != nil {
			return err
		}
		return fmt.Errorf("%s %s: %w: no plan", day, lang, errIncomplete)
	}
	if plan.Published == len(plan.Assignments) {
		return err
	}
	if err == nil {
		err = errIncomplete
	}
	progress, readErr := dailyProgress(ctx, db, lang, plan)
	if readErr != nil {
		return errors.Join(err, readErr)
	}
	return fmt.Errorf("%s: %w", progress, err)
}

// Completed days, paused settings and full unread stock need no dictionary
// or adapter access.
func publishDay(ctx context.Context, db *sql.DB, lexicon, lang string, source generator.StockSource, instant time.Time) (err error) {
	day := instant.Format(time.DateOnly)
	quota, err := database.DailyQuota(ctx, db, lang, day)
	if err != nil {
		return err
	}
	if quota == 0 {
		plan, err := database.DailyPlan(ctx, db, lang, day)
		if err != nil || plan != nil {
			return err
		}
		// Freeze an empty plan without opening the dictionary. Later reading
		// cannot expand this day's allotment.
		source.Now = func() time.Time { return instant }
		return source.Daily(ctx, db, nil, lang)
	}
	lex, err := database.OpenLexicon(ctx, lexicon)
	if err != nil {
		return fmt.Errorf("open dictionary: %w", err)
	}
	defer func() { err = errors.Join(err, lex.Close()) }()
	return source.Daily(ctx, db, lex, lang)
}

func maintainStock(ctx context.Context, db *sql.DB, lexicon, lang string, dailyCalls int, generate generator.Generate) error {
	source := maintenanceSource(db, lang, dailyCalls, generate, nil)
	var exhaustedDay string
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		day := time.Now().Format(time.DateOnly)
		delay := maintenanceInterval
		if day != exhaustedDay {
			if err := dailyPass(ctx, db, lexicon, lang, source); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				slog.Warn("daily generation incomplete", "language", lang, "error", err)
				if errors.Is(err, errDailyCalls) {
					exhaustedDay = day
				} else if time.Now().Format(time.DateOnly) == day {
					delay = maintenanceBackoff
				}
			}
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}
