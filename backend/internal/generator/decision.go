package generator

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"unicode"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// The learner response is a feasibility check before drafting. Only the
// actual dialogue is evidence for publication or learner activity.
type speakingDecision struct {
	Condition string `json:"condition"`
	Response  string `json:"response,omitempty"`
	Surface   string `json:"surface,omitempty"`
	Outcome   string `json:"outcome"`
	IfChanged string `json:"ifChanged,omitempty"`
}

// A target cannot be reassigned. Test the proposed usage with the same
// dictionary and boundary rules as a draft before spending a writing call.
// A malformed choice does not discard a usable independent alternative.
func (p plan) feasibleOptions(ctx context.Context, lex *sql.DB, lang, raw string, n int) ([]sceneBrief, error) {
	options, err := p.writingOptions(raw, n)
	if err != nil {
		return nil, rejectedDraft(err)
	}

	valid := options[:0]
	var rejected error
	for _, sc := range options {
		d := sc.Decision
		d.Surface = ""
		if sc.Sense != "" {
			evidence := p.evidence(sc.Sense)
			if evidence == nil {
				return nil, fmt.Errorf("missing planned evidence for %q", sc.Sense)
			}
			surface, err := plannedSurface(ctx, lex, lang, d.Response, *evidence)
			if err != nil {
				return nil, err
			}
			if surface == "" {
				if p.Target != nil {
					rejected = errors.Join(rejected, fmt.Errorf("no unique dictionary form in %q", d.Response))
					continue
				}
				// A curriculum suggestion may be dropped before it binds the writer.
				sc.Sense = ""
			}
			d.Surface = surface
		}
		if n == 1 && len(valid) > 0 && sameDecision(valid[0], sc) {
			continue
		}
		valid = append(valid, sc)
	}
	if len(valid) == 0 {
		return nil, rejectedDraft(fmt.Errorf("no usable learner response for %q: %w", p.Target.Sense, rejected))
	}
	return valid, nil
}

func sameDecision(a, b sceneBrief) bool {
	return situationKey(a.Goal) == situationKey(b.Goal) &&
		situationKey(a.Decision.Condition) == situationKey(b.Decision.Condition) &&
		situationKey(a.Decision.Outcome) == situationKey(b.Decision.Outcome)
}

// The model provides speech only. Search the original text for a verified
// form of the assigned sense, retaining the same longest-prefix and word
// boundaries used in drafting. Do not trust a model-selected offset.
func plannedSurface(ctx context.Context, lex *sql.DB, lang, text string, evidence curriculumSense) (string, error) {
	runes := []rune(text)
	for i := range runes {
		// An explicitly selected kanji headword can follow an adverb or
		// inflected word. Do not cut into an adjacent kanji compound.
		if lang == "ja" && i > 0 && !japaneseSpanStart(runes, i) && !(unicode.Is(unicode.Han, runes[i]) && unicode.Is(unicode.Hiragana, runes[i-1])) {
			continue
		}
		if lang == "en" && i > 0 && unicode.IsLetter(runes[i-1]) {
			continue
		}
		if !unicode.IsLetter(runes[i]) {
			continue
		}
		form, err := database.ExcerptForm(ctx, lex, lang, evidence.Sense, evidence.Lemma, string(runes[i:min(i+120, len(runes))]))
		if err != nil {
			return "", fmt.Errorf("%w: %w", errLexicon, err)
		}
		if form == "" {
			continue
		}
		start, end, err := uniqueSurfaceRange(text, form)
		if err != nil {
			continue
		}
		err = checkUsageBoundary(ctx, lex, lang, text, wire.Usage{Start: start, End: end, Surface: form, Lemma: evidence.Lemma, Sense: evidence.Sense})
		if errors.Is(err, errLexicon) {
			return "", err
		}
		if err == nil {
			return form, nil
		}
	}
	return "", ctx.Err()
}

// Preserve the task while keeping the planner's sample answer and alternative
// world out of the writer and judge. Old staged scenes have no decision.
func (s sceneBrief) assignment() sceneBrief {
	if d := s.Decision; d != nil {
		s.Decision = &speakingDecision{Condition: d.Condition, Outcome: d.Outcome}
		if s.Sense != "" {
			s.Decision.Surface = d.Surface
		}
		s.Progression = nil
	}
	return s
}

// Optional annotations can belong to either speaker. A sense chosen for the
// learner's response must occur on their side, including after correction.
func (s sceneBrief) matchesSpeaker(p wire.Practice) bool {
	if s.Sense == "" {
		return true
	}
	if s.Decision == nil {
		return usesSense(p, s.Sense)
	}
	for _, line := range p.Lines {
		if !line.Mine {
			continue
		}
		for _, u := range line.Uses {
			if u.Sense == s.Sense {
				return true
			}
		}
	}
	return false
}
