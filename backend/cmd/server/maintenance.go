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

// The database counts calls per language and UTC day across restarts.
type callBudget struct {
	db    *sql.DB
	lang  string
	limit int
}

func (b *callBudget) take(ctx context.Context) error {
	ok, err := database.ClaimDailyCall(ctx, b.db, b.lang, b.limit)
	if err != nil {
		return err
	}
	if !ok {
		return errDailyCalls
	}
	return nil
}

func (b *callBudget) beforeGroup(ctx context.Context, calls int) error {
	used, err := database.DailyCalls(ctx, b.db, b.lang)
	if err != nil {
		return err
	}
	if calls <= 0 || b.limit-used < calls {
		return errDailyCalls
	}
	return nil
}

func (b *callBudget) wrap(generate generator.Generate) generator.Generate {
	return func(ctx context.Context, prompt string) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if err := b.take(ctx); err != nil {
			return "", err
		}
		return generate(ctx, prompt)
	}
}

func maintenanceSource(ctx context.Context, db *sql.DB, lang string, dailyCalls int, generate generator.Generate) generator.StockSource {
	budget := &callBudget{db: db, lang: lang, limit: dailyCalls}
	return generator.StockSource{Planned: true, Request: budget.wrap(generate), BeforeGroup: func(calls int) error {
		return budget.beforeGroup(ctx, calls)
	}}
}

// targetStock runs the same planned pipeline as maintenance without a daily budget.
func targetStock(ctx context.Context, db, lex *sql.DB, lang string, target, batch int, generate generator.Generate) error {
	return (generator.StockSource{Planned: true, Request: generate}).Refill(ctx, db, lex, lang, target, batch)
}

// Open the dictionary only during a refill so it can be replaced on Windows
// between passes. A single worker runs each pass to completion.
func maintenancePass(ctx context.Context, db *sql.DB, lexicon, lang string, target, low, batch int, source generator.StockSource) (err error) {
	stock, err := database.Unread(ctx, db, lang)
	if err != nil {
		return err
	}
	active, err := database.MaintenanceActive(ctx, db, lang)
	if err != nil {
		return err
	}
	if stock >= target {
		if active {
			return database.SetMaintenanceActive(ctx, db, lang, false)
		}
		return nil
	}
	if !active && stock > low {
		pending, err := database.PendingReview(ctx, db, lang)
		if err != nil || pending == "" {
			return err
		}
	}
	if !active {
		if err := database.SetMaintenanceActive(ctx, db, lang, true); err != nil {
			return err
		}
	}
	lex, err := database.OpenLexicon(ctx, lexicon)
	if err != nil {
		return fmt.Errorf("open dictionary: %w", err)
	}
	defer func() { err = errors.Join(err, lex.Close()) }()
	refillErr := source.Refill(ctx, db, lex, lang, target, batch)
	stock, err = database.Unread(ctx, db, lang)
	if err == nil && stock >= target {
		err = database.SetMaintenanceActive(ctx, db, lang, false)
	}
	return errors.Join(refillErr, err)
}

func maintainStock(ctx context.Context, db *sql.DB, lexicon, lang string, target, low, batch, dailyCalls int, generate generator.Generate) error {
	bounded := maintenanceSource(ctx, db, lang, dailyCalls, generate)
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
