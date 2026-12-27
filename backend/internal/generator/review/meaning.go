package review

import (
	"slices"
	"strings"
	"unicode"

	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// LocalEdit produces a new candidate for independent review. Never change
// dialogue content to fit a faulty introduction.
func (v Verdict) LocalEdit(p wire.Practice) (lesson.Draft, bool) {
	if v.setupOnly && v.Decision == Revise {
		s := strings.TrimSpace(v.Review.CorrectedSituation)
		if !lesson.Korean(s) || s == strings.TrimSpace(p.Situation) {
			return lesson.Draft{}, false
		}
		draft := lesson.FromPractice(p)
		draft.Situation = s
		return draft, true
	}
	return v.correctMeanings(p)
}

func (v Verdict) correctMeanings(p wire.Practice) (lesson.Draft, bool) {
	if !v.cardsOnly || v.Decision != Revise {
		return lesson.Draft{}, false
	}
	// Resolve the same UTF-16 evidence on a private copy so even
	// overlapping cards and repeated surfaces stay distinct.
	p.Lines = slices.Clone(p.Lines)
	for i := range p.Lines {
		line := &p.Lines[i]
		line.Uses = slices.Clone(line.Uses)
		line.Chunks = slices.Clone(line.Chunks)
	}
	changed := make(map[*wire.Usage]bool)
	for _, f := range v.Review.Cards {
		if f.Field != "meaning" || !lesson.Korean(f.Replacement) {
			return lesson.Draft{}, false
		}
		target, err := f.target(p.Lines)
		if err != nil || target == nil || changed[target] {
			return lesson.Draft{}, false
		}
		// If the same wording appears in the translation, the editor
		// must consider both together.
		before := compactGloss(target.Meaning)
		if before == compactGloss(f.Replacement) || strings.Contains(compactGloss(p.Lines[*f.Line].Translation), before) {
			return lesson.Draft{}, false
		}
		target.Meaning = f.Replacement
		changed[target] = true
	}
	return lesson.FromPractice(p), true
}

func compactGloss(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			return -1
		}
		return r
	}, s)
}
