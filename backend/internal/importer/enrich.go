package importer

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/generator/review"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// Enrich reviews one generated practice without replacing the original.
func Enrich(ctx context.Context, db, lex *sql.DB, src io.Reader, request func(context.Context, string) (string, error)) error {
	p, err := Parse(ctx, lex, src)
	if err != nil {
		return err
	}
	if request == nil || len(p.Lines) > 8 || !slices.Contains(lesson.Categories(), p.Category) {
		return errors.New("enrichment requires a reviewer and a generated practice with 2–8 lines and a catalog category")
	}
	if err := publication.CheckEnrichment(ctx, db, p); err != nil {
		return err
	}
	prompt, err := review.EnrichPrompt(ctx, lex, p)
	if err != nil {
		return err
	}
	raw, err := request(ctx, prompt)
	if err != nil {
		return fmt.Errorf("review lookup cards: %w", err)
	}
	if len(raw) > publication.MaxStageBytes {
		return errors.New("enrichment response too large")
	}
	v, err := review.Parse(raw)
	if err != nil {
		return err
	}
	if v.Decision != review.Correct {
		return fmt.Errorf("no enrichment: %s %s", v.Decision, v.Reason)
	}
	next, err := enrichedPractice(ctx, lex, p, *v.Draft)
	if err != nil {
		return err
	}
	if err := publication.SaveEnriched(ctx, db, p, next); err != nil {
		return err
	}
	slog.Info("enriched practice queued", "id", next.ID)
	return nil
}

func enrichedPractice(ctx context.Context, lex *sql.DB, p wire.Practice, edit lesson.Draft) (wire.Practice, error) {
	if len(edit.Lines) != len(p.Lines) {
		return wire.Practice{}, errors.New("enrichment changed line count")
	}
	// Only card lists may come from the model, never the dialogue or its metadata.
	draft := lesson.FromPractice(p)
	for i, line := range edit.Lines {
		if line.Text != p.Lines[i].Text || line.Mine != p.Lines[i].Mine {
			return wire.Practice{}, fmt.Errorf("enrichment changed dialogue on line %d", i+1)
		}
		draft.Lines[i].Uses, draft.Lines[i].Chunks = line.Uses, line.Chunks
	}
	convert := draft.Practice
	if p.Version() == wire.Version {
		convert = draft.ExistingPractice
	}
	return convert(ctx, lex, p.Lang, rand.Text(), time.Now().UnixMilli(), p.Category)
}
