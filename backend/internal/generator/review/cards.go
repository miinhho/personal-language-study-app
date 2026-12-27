package review

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"

	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/lexicon"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// The editor only receives findings grounded in this version of the dialogue.
type cardFinding struct {
	Line        *int   `json:"line"`
	Start       *int   `json:"start,omitempty"`
	Surface     string `json:"surface"`
	Field       string `json:"field"`
	Replacement string `json:"replacement"`
	Reason      string `json:"reason"`
}

func checkCard(ctx context.Context, lex *sql.DB, p wire.Practice, data []byte) (cardFinding, error) {
	var card cardFinding
	if err := json.Unmarshal(data, &card, json.RejectUnknownMembers(true)); err != nil {
		return card, &InvalidReport{err}
	}
	target, err := card.target(p.Lines)
	if err != nil {
		return card, &InvalidReport{err}
	}
	// A verified objection still needs editing when its proposed fix is
	// unsafe. Never turn an invalid suggestion into a removal instruction.
	if strings.TrimSpace(card.Replacement) == "" {
		card.Replacement = ""
		return card, nil
	}
	switch card.Field {
	case "sense":
		if err := card.verifySense(ctx, lex, p.Lang, target); err != nil {
			var invalid *InvalidReport
			if !errors.As(err, &invalid) {
				return card, err
			}
			card.Replacement = ""
		}
	case "boundary":
		if !strings.Contains(p.Lines[*card.Line].Text, card.Replacement) {
			card.Replacement = ""
		}
	}
	return card, nil
}

// target resolves the exact occurrence cited in the review. A missing card
// can refer to a repeated phrase already annotated elsewhere on the line.
func (f cardFinding) target(lines []wire.Line) (*wire.Usage, error) {
	if f.Line == nil || *f.Line < 0 || *f.Line >= len(lines) || strings.TrimSpace(f.Reason) == "" || strings.TrimSpace(f.Surface) == "" {
		return nil, errors.New("incomplete card finding")
	}
	line := lines[*f.Line]
	start, end, err := lesson.QuoteRange(line.Text, f.Surface, f.Start)
	if err != nil {
		return nil, fmt.Errorf("invalid card evidence: %w", err)
	}
	var current *wire.Usage
	for i, u := range line.Uses {
		if u.Start == start && u.End == end && u.Surface == f.Surface {
			current = &line.Uses[i]
			break
		}
	}
	for i, c := range line.Chunks {
		if c.Start == start && c.End == end && c.Surface == f.Surface {
			if f.Field == "sense" {
				return nil, errors.New("a phrase card has no dictionary sense")
			}
			current = &line.Chunks[i]
			break
		}
	}
	if f.Field == "missing" {
		if strings.TrimSpace(f.Replacement) == "" {
			return nil, errors.New("empty gloss for missing card")
		}
		if current != nil {
			return nil, errors.New("proposed card already present")
		}
	} else {
		if current == nil {
			return nil, errors.New("no such card on cited line")
		}
		switch f.Field {
		case "boundary":
			if f.Replacement == current.Surface {
				return nil, errors.New("invalid boundary change")
			}
		case "meaning":
			if strings.TrimSpace(f.Replacement) == current.Meaning {
				return nil, errors.New("unchanged meaning")
			}
		case "sense":
			if f.Replacement == current.Sense {
				return nil, errors.New("unchanged sense")
			}
		case "remove":
			if f.Replacement != "" {
				return nil, errors.New("removal cannot replace a card")
			}
		default:
			return nil, errors.New("unknown card field")
		}
	}
	return current, nil
}

func (f cardFinding) feedback() string {
	location := fmt.Sprintf("Line %d", *f.Line)
	if f.Start != nil {
		location += fmt.Sprintf(" at UTF-16 start %d", *f.Start)
	}
	if f.Field != "remove" && f.Replacement == "" {
		return fmt.Sprintf("%s, check %s of %q independently (no verified replacement): %s", location, f.Field, f.Surface, f.Reason)
	}
	return fmt.Sprintf("%s, %s %q -> %q: %s", location, f.Field, f.Surface, f.Replacement, f.Reason)
}

// The editor must be able to use the suggested ID without changing the
// cited surface or lemma. A dictionary failure belongs to the host.
func (f cardFinding) verifySense(ctx context.Context, lex *sql.DB, lang string, target *wire.Usage) error {
	if strings.TrimSpace(f.Replacement) != f.Replacement || strings.HasPrefix(f.Replacement, "chunk:") {
		return &InvalidReport{errors.New("invalid dictionary ID")}
	}
	valid, err := lexicon.ValidSurface(ctx, lex, lang, f.Replacement, target.Lemma, target.Surface)
	if err != nil {
		return fmt.Errorf("check proposed sense: %w", err)
	}
	if !valid {
		return &InvalidReport{errors.New("replacement sense does not match this surface and lemma")}
	}
	entry, err := lexicon.SenseContext(ctx, lex, lang, f.Replacement)
	if err != nil {
		return fmt.Errorf("read proposed sense: %w", err)
	}
	if strings.TrimSpace(entry.Target.Gloss) == "" {
		return &InvalidReport{errors.New("replacement sense has no definition")}
	}
	return nil
}
