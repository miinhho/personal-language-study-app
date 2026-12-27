package review

import (
	"slices"
	"strings"
	"unicode"

	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// CorrectMeanings returns a new candidate only when every finding is a
// distinct, local gloss correction. The reviewed practice stays untouched.
func (v Verdict) CorrectMeanings(p wire.Practice) (lesson.Draft, bool) {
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
