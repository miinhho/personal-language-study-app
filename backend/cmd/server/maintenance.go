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

var errDailyCalls = errors.New("daily ACP call limit reached or insufficient calls remain for the group")

// The maintenance worker runs serially. Its budget counts every adapter
// invocation, including reviews and repairs, and resets on process restart.
type callBudget struct {
	day   string
	used  int
	limit int
}

func (b *callBudget) resetDay(now time.Time) {
	day := now.UTC().Format(time.DateOnly)
	if day > b.day {
		b.day, b.used = day, 0
	}
}

func (b *callBudget) take(now time.Time) error {
	b.resetDay(now)
	if b.used >= b.limit {
		return errDailyCalls
	}
	b.used++
	return nil
}

func (b *callBudget) beforeGroup(calls int) error {
	b.resetDay(time.Now())
	if calls <= 0 || b.limit-b.used < calls {
		return errDailyCalls
	}
	return nil
}

func (b *callBudget) wrap(generate generator.Generate) generator.Generate {
	return func(ctx context.Context, prompt string) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		now := time.Now()
		b.resetDay(now)
		if err := b.take(now); err != nil {
			return "", err
		}
		return generate(ctx, prompt)
	}
}

// Open the dictionary only during a refill so it can be replaced on Windows
// between passes. A single worker runs each pass to completion.
func maintenancePass(ctx context.Context, db *sql.DB, lexicon, lang string, target, low, batch int, source generator.StockSource) (err error) {
	stock, err := database.Unread(ctx, db, lang)
	if err != nil || stock >= target {
		return err
	}
	if stock > low {
		pending, err := database.PendingReview(ctx, db, lang)
		if err != nil || pending == "" {
			return err
		}
	}
	lex, err := database.OpenLexicon(ctx, lexicon)
	if err != nil {
		return fmt.Errorf("open dictionary: %w", err)
	}
	defer func() { err = errors.Join(err, lex.Close()) }()
	return source.Refill(ctx, db, lex, lang, target, batch)
}

func maintainStock(ctx context.Context, db *sql.DB, lexicon, lang string, target, low, batch, dailyCalls int, generate generator.Generate) error {
	budget := &callBudget{limit: dailyCalls}
	bounded := generator.StockSource{Request: budget.wrap(generate), BeforeGroup: budget.beforeGroup}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := maintenancePass(ctx, db, lexicon, lang, target, low, batch, bounded)
		delay := maintenanceInterval
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			slog.Warn("stock maintenance failed", "language", lang, "error", err)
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
