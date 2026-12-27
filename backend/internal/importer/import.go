// Package importer validates and queues external practices without consuming a daily assignment.
package importer

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"

	"github.com/miinhho/personal-language-study-app/backend/internal/generator/review"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// An adapter is optional for manual imports. When provided, its independent
// review must succeed before the practice or its outbox entry can be saved.
func Import(ctx context.Context, db, lex *sql.DB, src io.Reader, request func(context.Context, string) (string, error)) error {
	p, err := Parse(ctx, lex, src)
	if err != nil {
		return err
	}
	if request != nil {
		if err := checkReview(ctx, db, lex, p, request); err != nil {
			return err
		}
	}
	if err := publication.Save(ctx, db, p); err != nil {
		return err
	}
	slog.Info("practice queued", "id", p.ID)
	return nil
}

func checkReview(ctx context.Context, db, lex *sql.DB, p wire.Practice, generate func(context.Context, string) (string, error)) error {
	prompt, err := review.Prompt(ctx, db, lex, p)
	if err != nil {
		return err
	}
	raw, err := generate(ctx, prompt)
	if err != nil {
		return fmt.Errorf("review import: %w", err)
	}
	v, err := review.Parse(ctx, lex, p, raw)
	if err != nil {
		return err
	}
	if v.Decision != review.Approve {
		return fmt.Errorf("review rejected import: %s", v.Feedback)
	}
	raw, err = generate(ctx, review.Transcript(p.Lines))
	if err != nil {
		return fmt.Errorf("review transcript: %w", err)
	}
	report, err := review.CheckTranscript(raw, len(p.Lines))
	if err != nil {
		return err
	}
	if *report.Gap != "" {
		return fmt.Errorf("transcript rejected import: %s", *report.Gap)
	}
	return nil
}
