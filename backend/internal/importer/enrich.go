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
	"github.com/miinhho/personal-language-study-app/backend/internal/study"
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
	raw, err := publication.Request(ctx, db, p.Lang, p.ID, "enrichment", prompt, request)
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
	next.Study, err = enrichedStudy(ctx, lex, p, next)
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
	return draft.ExistingPractice(ctx, lex, p.Lang, rand.Text(), time.Now().UnixMilli(), p.Category)
}

// Inserted uses can move an old card to another index. Match the unchanged
// occurrence and copy its supplement only into the projection, never the event.
func enrichedStudy(ctx context.Context, lex *sql.DB, original, next wire.Practice) (*wire.Study, error) {
	if original.Study != nil {
		next.Lines = slices.Clone(next.Lines)
		for i, line := range next.Lines {
			next.Lines[i].Uses = slices.Clone(line.Uses)
			for j, u := range line.Uses {
				if k := slices.Index(original.Lines[i].Uses, u); k >= 0 {
					next.Lines[i].Uses[j].BaseMeaning = original.Study.Lines[i].Uses[k].BaseMeaning
				}
			}
		}
	}
	return study.Build(ctx, lex, next)
}
