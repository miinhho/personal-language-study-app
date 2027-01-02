package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/acp"
	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/generator"
	"github.com/miinhho/personal-language-study-app/backend/internal/metrics"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
)

const (
	maintenanceInterval = 5 * time.Minute
	maintenanceBackoff  = 30 * time.Minute
)

var errIncomplete = errors.New("daily publication incomplete")

func maintenanceSource(dailyCalls int, generate generator.Generate, now func() time.Time) generator.Publisher {
	return generator.Publisher{Request: generate, Now: now, DailyCalls: dailyCalls}
}

func dailyProgress(ctx context.Context, db *sql.DB, lang string, plan *publication.DayPlan, limit int) (string, error) {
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
	if limit == 0 {
		status += fmt.Sprintf(", default limit=%d", generator.DefaultDailyCalls(planned))
	} else {
		status += fmt.Sprintf(", invocation limit=%d", limit)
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
	return day, runDailyForDay(ctx, db, lexicon, lang, source, day)
}

func runDailyForDay(ctx context.Context, db *sql.DB, lexicon, lang string, source generator.Publisher, day string) error {
	if err := publication.GenerationReady(ctx, db, day); err != nil {
		return err
	}
	err := publishDay(ctx, db, lexicon, lang, source, day)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// Running out of capacity, crossing midnight or exhausting a call budget
	// cannot turn an incomplete publication target into a successful command.
	plan, readErr := publication.DailyPlan(ctx, db, lang, day)
	if readErr != nil {
		return errors.Join(err, readErr)
	}
	if plan == nil {
		if err != nil {
			return err
		}
		return fmt.Errorf("%s %s: %w: no plan", day, lang, errIncomplete)
	}
	if metrics.Enabled(ctx) {
		if calls, e := publication.DailyCallsForDay(ctx, db, lang, day); e == nil {
			limit := source.DailyCalls
			if limit == 0 {
				limit = generator.DefaultDailyCalls(len(plan.Assignments))
			}
			status := "complete"
			switch {
			case errors.Is(err, acp.ErrToolFailed):
				status = "tool_failed"
			case errors.Is(err, publication.ErrDailyCalls):
				status = "budget_exhausted"
			case errors.Is(err, generator.ErrProvider):
				status = "provider_failed"
			case err != nil || plan.Published != len(plan.Assignments):
				status = "incomplete"
			}
			metrics.Day(ctx, lang, day, len(plan.Assignments), plan.Published, calls, limit, status)
		}
	}
	if plan.Published == len(plan.Assignments) {
		return err
	}
	if err == nil {
		err = errIncomplete
	}
	progress, readErr := dailyProgress(ctx, db, lang, plan, source.DailyCalls)
	if readErr != nil {
		return errors.Join(err, readErr)
	}
	return fmt.Errorf("%s: %w", progress, err)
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

type maintenanceSchedule struct {
	exhaustedDay  string
	providerDelay time.Duration
}

// Back off across consecutive provider failures, but never carry yesterday's
// wait into a new plan. A rejected lesson is handled within the publisher.
func (s *maintenanceSchedule) after(day string, err error, now time.Time) time.Duration {
	if !errors.Is(err, generator.ErrProvider) {
		s.providerDelay = 0
	}
	if now.Format(time.DateOnly) != day {
		s.providerDelay = 0
		return 0
	}
	delay := maintenanceInterval
	switch {
	case errors.Is(err, publication.ErrDailyCalls), errors.Is(err, publication.ErrDeferred), errors.Is(err, generator.ErrAssignmentsExhausted):
		s.exhaustedDay = day
	case errors.Is(err, generator.ErrProvider):
		s.providerDelay = min(2*time.Hour, max(maintenanceBackoff, 2*s.providerDelay))
		delay = s.providerDelay
	case err != nil:
		delay = maintenanceBackoff
	}
	midnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
	if until := midnight.Sub(now); until > 0 && until <= delay {
		s.providerDelay = 0
		return until
	}
	return delay
}

func maintainStock(ctx context.Context, db *sql.DB, lexicon, lang string, dailyCalls int, generate generator.Generate) error {
	source := maintenanceSource(dailyCalls, generate, nil)
	var schedule maintenanceSchedule
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		delay := maintenanceInterval
		if time.Now().Format(time.DateOnly) != schedule.exhaustedDay {
			day, err := runDaily(ctx, db, lexicon, lang, source)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if errors.Is(err, publication.ErrRestored) || errors.Is(err, acp.ErrToolFailed) {
				return err
			}
			delay = schedule.after(day, err, time.Now())
			if err != nil {
				slog.Warn("daily generation incomplete", "language", lang, "error", err, "deferredUntilTomorrow", schedule.exhaustedDay == day)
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
