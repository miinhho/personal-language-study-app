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
	ok, err := database.ClaimDailyCallForDay(ctx, b.db, b.lang, day, b.limit)
	if err != nil {
		return err
	}
	if !ok {
		return errDailyCalls
	}
	return nil
}

func maintenanceSource(db *sql.DB, lang string, dailyCalls int, generate generator.Generate, now func() time.Time) generator.StockSource {
	budget := &callBudget{db: db, lang: lang, limit: dailyCalls}
	return generator.StockSource{Request: generate, Now: now, BeforeCall: budget.take}
}

// Check the local-day quota before opening the dictionary. Completed days,
// paused settings and full unread stock need no dictionary or adapter access.
func dailyPass(ctx context.Context, db *sql.DB, lexicon, lang string, source generator.StockSource) (err error) {
	now := time.Now
	if source.Now != nil {
		now = source.Now
	}
	instant := now()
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
	var reportedDay string
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		day := time.Now().Format(time.DateOnly)
		err := dailyPass(ctx, db, lexicon, lang, source)
		if err == nil {
			var plan *database.DayPlan
			plan, err = takePartialPlan(ctx, db, lang, day, &reportedDay)
			if plan != nil {
				planned := len(plan.Assignments)
				slog.Warn("daily generation completed with shortfall", "language", lang, "day", day,
					"published", plan.Published, "planned", planned, "shortfall", planned-plan.Published)
			}
		}
		delay := maintenanceInterval
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			slog.Warn("daily generation failed", "language", lang, "error", err)
			delay = maintenanceBackoff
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

// Report a completed partial plan once per worker and local day. A paused or
// full shelf has no assignments and needs no warning.
func takePartialPlan(ctx context.Context, db *sql.DB, lang, day string, reportedDay *string) (*database.DayPlan, error) {
	if *reportedDay == day {
		return nil, nil
	}
	plan, err := database.DailyPlan(ctx, db, lang, day)
	if err != nil || plan == nil {
		return nil, err
	}
	planned := len(plan.Assignments)
	if planned == 0 || plan.Slot < planned || plan.Published >= planned {
		return nil, nil
	}
	*reportedDay = day
	return plan, nil
}
