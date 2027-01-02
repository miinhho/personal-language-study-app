package review

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/lexicon"
)

// The reviewer edits a checkpoint. Only the PC binds a dictionary identity
// and decides which existing card occupies a given occurrence.
type changes struct {
	Title     *string      `json:"title"`
	Situation *string      `json:"situation"`
	Tags      []string     `json:"tags"`
	Lines     []lineChange `json:"lines"`
}

type lineChange struct {
	Line        int          `json:"line"`
	Text        *string      `json:"text"`
	Translation *string      `json:"translation"`
	Annotated   *string      `json:"annotated"`
	Cards       []cardChange `json:"cards"`
}

type cardChange struct {
	Surface     string  `json:"surface"`
	Start       *int    `json:"start"`
	Meaning     string  `json:"meaning"`
	BaseMeaning string  `json:"baseMeaning,omitempty"`
	Gloss       *string `json:"gloss"`
	Chunk       bool    `json:"chunk"`
	Remove      bool    `json:"remove"`
}

func (c changes) apply(ctx context.Context, db *sql.DB, lang string, draft lesson.Draft) (*lesson.Draft, error) {
	if c.Title == nil && c.Situation == nil && c.Tags == nil && len(c.Lines) == 0 {
		return nil, lesson.Invalid("changes", "specify a correction")
	}
	if c.Title != nil {
		draft.Title = *c.Title
	}
	if c.Situation != nil {
		draft.Situation = *c.Situation
	}
	if c.Tags != nil {
		draft.Tags = c.Tags
	}

	// Never mutate the writer's arrays, even if a later check fails.
	draft.Lines = slices.Clone(draft.Lines)
	seen := make(map[int]bool)
	for _, edit := range c.Lines {
		if edit.Line < 1 || edit.Line > len(draft.Lines) || seen[edit.Line] {
			return nil, lesson.Invalid("changes.lines", "expected one edit per original line (1–%d), got %d", len(draft.Lines), edit.Line)
		}
		seen[edit.Line] = true
		line := &draft.Lines[edit.Line-1]
		if err := edit.apply(ctx, db, lang, line); err != nil {
			return nil, err
		}
	}
	return &draft, nil
}

func (e lineChange) apply(ctx context.Context, db *sql.DB, lang string, line *lesson.Line) error {
	path := fmt.Sprintf("line %d", e.Line)
	original := line.Text
	rewrite := e.Text != nil && *e.Text != line.Text
	if rewrite {
		if e.Translation == nil || (lang == "ja" && e.Annotated == nil) {
			return lesson.Invalid(path, "rewritten text needs a translation and, for Japanese, annotated")
		}
		line.Text = *e.Text
	}
	if e.Translation != nil {
		line.Translation = *e.Translation
	}
	if e.Annotated != nil {
		line.Reading, line.Annotated = "", *e.Annotated
	}
	if !rewrite && len(e.Cards) == 0 {
		if e.Translation == nil && e.Annotated == nil {
			return lesson.Invalid(path, "empty line edit")
		}
		return nil
	}
	return e.editCards(ctx, db, lang, path, original, line)
}

// Quotes are keyed by occurrence, not by the kind of card occupying it.
// A malformed quote can only be deleted by its literal original coordinates.
type quote struct {
	surface string
	start   int
}

func originalQuote(lang, text, surface string, start *int) quote {
	lo, _, exact, err := lesson.PhraseRange(lang, text, surface, start)
	if err == nil {
		return quote{exact, lo}
	}
	if start == nil {
		return quote{surface, -1}
	}
	return quote{surface, *start}
}

type target struct {
	use   *lesson.Use
	count int
}

type cardPlan struct {
	targets  []target
	edits    map[quote]*target
	removals map[quote]bool
}

func (e lineChange) planCards(lang, path, original, text string) (cardPlan, error) {
	targets := make([]target, len(e.Cards))
	edits := make(map[quote]*target)
	removals := make(map[quote]bool)
	for i, card := range e.Cards {
		if card.Remove {
			q := originalQuote(lang, original, card.Surface, card.Start)
			if _, duplicate := removals[q]; duplicate || card.Gloss != nil || card.Chunk || card.Meaning != "" || card.BaseMeaning != "" {
				return cardPlan{}, lesson.Invalid(path, "remove %q once, without replacement fields", card.Surface)
			}
			removals[q] = false
			continue
		}
		start, _, err := lesson.CardRange(lang, text, card.Surface, card.Start)
		if err != nil {
			return cardPlan{}, lesson.Invalid(path, "%q: %v", card.Surface, err)
		}
		at := quote{card.Surface, start}
		if edits[at] != nil {
			return cardPlan{}, lesson.Invalid(path, "edit %q at %d only once", card.Surface, start)
		}
		if !lesson.Korean(card.Meaning) || (card.Chunk && card.Gloss != nil) {
			return cardPlan{}, lesson.Invalid(path, "supply a Korean meaning and only one card type for %q", card.Surface)
		}
		edits[at] = &targets[i]
	}

	return cardPlan{targets, edits, removals}, nil
}

func (e lineChange) editCards(ctx context.Context, db *sql.DB, lang, path, original string, line *lesson.Line) error {
	plan, err := e.planCards(lang, path, original, line.Text)
	if err != nil {
		return err
	}
	// Retain the dictionary binding across a wording change only when
	// both the old and the new occurrence are unambiguous.
	locate := func(surface string, start *int) (*target, bool, error) {
		q := originalQuote(lang, original, surface, start)
		if found, drop := plan.removals[q]; drop {
			// One remove must not silently erase every answer at this occurrence.
			if found && q.start >= 0 {
				kept := original == line.Text
				if !kept {
					// The wording can move a unique quote. Repeated quotes
					// need explicit removal and re-anchoring in the rewrite.
					_, _, oldErr := lesson.CardRange(lang, original, q.surface, nil)
					next, _, newErr := lesson.CardRange(lang, line.Text, q.surface, nil)
					kept = oldErr == nil && newErr == nil && plan.edits[quote{q.surface, next}] == nil
				}
				if kept {
					return nil, false, lesson.Invalid(path, "multiple cards at %q start %d: replace with one gloss or chunk:true instead of remove", q.surface, q.start)
				}
			}
			if original == line.Text && plan.edits[q] != nil {
				return nil, false, lesson.Invalid(path, "replace %q in one edit without remove", surface)
			}
			plan.removals[q] = true
			return nil, true, nil
		}
		if original != line.Text {
			_, _, oldErr := lesson.CardRange(lang, original, q.surface, nil)
			next, _, newErr := lesson.CardRange(lang, line.Text, q.surface, nil)
			if oldErr != nil || newErr != nil {
				return nil, false, lesson.Invalid(path, "cannot transfer %q uniquely. Explicitly remove the original card and supply the appropriate new quote", surface)
			}
			q.start = next
		}
		return plan.edits[q], false, nil
	}
	uses, chunks := make([]lesson.Use, 0, len(line.Uses)), make([]lesson.Chunk, 0, len(line.Chunks))
	for _, u := range line.Uses {
		t, drop, err := locate(u.Surface, u.Start)
		if err != nil {
			return err
		}
		if drop {
			continue
		}
		if original != line.Text {
			u.Start = nil
		}
		if t != nil {
			t.use = &u
			t.count++
		} else {
			uses = append(uses, u)
		}
	}
	for _, c := range line.Chunks {
		t, drop, err := locate(c.Surface, c.Start)
		if err != nil {
			return err
		}
		if drop {
			continue
		}
		if original != line.Text {
			c.Start = nil
		}
		if t != nil {
			t.count++
		} else {
			chunks = append(chunks, c)
		}
	}
	for q, found := range plan.removals {
		if !found {
			return lesson.Invalid(path, "no original card at %q. For repeated quotes include start", q.surface)
		}
	}

	for i, card := range e.Cards {
		if card.Remove {
			continue
		}
		t := plan.targets[i]
		if t.count > 1 && card.Gloss == nil && !card.Chunk {
			return lesson.Invalid(path, "choose a gloss or chunk:true to resolve conflicting cards for %q", card.Surface)
		}
		if card.Gloss != nil {
			sense, err := lexicon.ResolveGloss(ctx, db, lang, card.Surface, *card.Gloss)
			if errors.Is(err, sql.ErrNoRows) {
				return lesson.Invalid(path, "no unique dictionary match for %q with gloss %q. Copy the full gloss from lookup for this surface, or use a contextual card when no unique sense fits", card.Surface, *card.Gloss)
			}
			if err != nil {
				return fmt.Errorf("resolve editorial definition: %w", err)
			}
			t.use = &lesson.Use{Surface: card.Surface, Start: card.Start, Lemma: sense.Lemma, Sense: sense.ID}
		}
		if t.use != nil && !card.Chunk {
			if card.BaseMeaning != "" {
				t.use.BaseMeaning = card.BaseMeaning
			}
			t.use.Meaning = card.Meaning
			uses = append(uses, *t.use)
		} else {
			if card.BaseMeaning != "" {
				return lesson.Invalid(path, "only dictionary words have a baseMeaning")
			}
			chunks = append(chunks, lesson.Chunk{Surface: card.Surface, Start: card.Start, Meaning: card.Meaning})
		}
	}
	line.Uses, line.Chunks = uses, chunks
	return nil
}
