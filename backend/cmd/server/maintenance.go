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
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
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

func (b *callBudget) take(ctx context.Context, day string, reserve int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	limit := b.limit
	if limit == 0 {
		plan, err := publication.DailyPlan(ctx, b.db, b.lang, day)
		if err != nil {
			return err
		}
		if plan == nil {
			return errors.New("missing publication plan")
		}
		// One writer and reviewer per planned publication, plus one spare
		// pair for the entire day. Publishing a staged result costs no calls.
		limit = 2*len(plan.Assignments) + 2
	}
	ok, err := publication.ClaimDailyCallForDay(ctx, b.db, b.lang, day, limit-reserve)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w (%d, need %d available)", errDailyCalls, limit, reserve+1)
	}
	return nil
}

func maintenanceSource(db *sql.DB, lang string, dailyCalls int, generate generator.Generate, now func() time.Time) generator.Publisher {
	budget := &callBudget{db: db, lang: lang, limit: dailyCalls}
	return generator.Publisher{Request: generate, Now: now, BeforeCall: budget.take}
}

func dailyProgress(ctx context.Context, db *sql.DB, lang string, plan *publication.DayPlan) (string, error) {
	if plan.Closed && plan.Assignments == nil {
		return fmt.Sprintf("%s daily for %s: closed without a plan", plan.Day, lang), nil
	}
	calls, err := publication.DailyCallsForDay(ctx, db, lang, plan.Day)
	if err != nil {
		return "", err
	}
	planned := len(plan.Assignments)
	status := fmt.Sprintf("%s daily for %s: %d/%d published, %d remaining, ACP calls=%d",
		plan.Day, lang, plan.Published, planned, planned-plan.Published, calls)
	if plan.Closed {
		status += " (closed)"
	}
	return status, nil
}

// Return the date actually checked so status and retries refer to that same day.
func runDaily(ctx context.Context, db *sql.DB, lexicon, lang string, source generator.Publisher) (string, error) {
	now := time.Now
	if source.Now != nil {
		now = source.Now
	}
	day := now().Format(time.DateOnly)
	if err := publication.GenerationReady(ctx, db, day); err != nil {
		return day, err
	}
	err := publishDay(ctx, db, lexicon, lang, source, day)
	if ctx.Err() != nil {
		return day, ctx.Err()
	}
	// Running out of capacity, crossing midnight or exhausting a call budget
	// cannot turn an incomplete publication target into a successful command.
	plan, readErr := publication.DailyPlan(ctx, db, lang, day)
	if readErr != nil {
		return day, errors.Join(err, readErr)
	}
	if plan == nil {
		if err != nil {
			return day, err
		}
		return day, fmt.Errorf("%s %s: %w: no plan", day, lang, errIncomplete)
	}
	if plan.Published == len(plan.Assignments) {
		return day, err
	}
	if err == nil {
		err = errIncomplete
	}
	progress, readErr := dailyProgress(ctx, db, lang, plan)
	if readErr != nil {
		return day, errors.Join(err, readErr)
	}
	return day, fmt.Errorf("%s: %w", progress, err)
}

// Completed days, paused settings and full unread stock need no dictionary
// or adapter access.
func publishDay(ctx context.Context, db *sql.DB, lexicon, lang string, source generator.Publisher, day string) (err error) {
	quota, err := publication.DailyQuota(ctx, db, lang, day)
	if err != nil {
		return err
	}
	if quota == 0 {
		plan, err := publication.DailyPlan(ctx, db, lang, day)
		if err != nil || plan != nil {
			return err
		}
		// Freeze an empty plan without opening the dictionary. Later reading
		// cannot expand this day's allotment.
		return source.DailyForDay(ctx, db, nil, lang, day)
	}
	lex, err := database.OpenLexicon(ctx, lexicon)
	if err != nil {
		return fmt.Errorf("open dictionary: %w", err)
	}
	defer func() { err = errors.Join(err, lex.Close()) }()
	return source.DailyForDay(ctx, db, lex, lang, day)
}

func maintainStock(ctx context.Context, db *sql.DB, lexicon, lang string, dailyCalls int, generate generator.Generate) error {
	source := maintenanceSource(db, lang, dailyCalls, generate, nil)
	var exhaustedDay string
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		delay := maintenanceInterval
		if time.Now().Format(time.DateOnly) != exhaustedDay {
			if day, err := runDaily(ctx, db, lexicon, lang, source); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if errors.Is(err, publication.ErrRestored) {
					return err
				}
				slog.Warn("daily generation incomplete", "language", lang, "error", err)
				if errors.Is(err, errDailyCalls) || errors.Is(err, publication.ErrDeferred) {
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
