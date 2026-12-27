package review

import "github.com/miinhho/personal-language-study-app/backend/internal/wire"

// CardChange describes one proposed change, not an instruction to apply it.
type CardChange struct {
	Line, Start                         int
	Text, Surface, Field, Before, After string
}

func (v Verdict) Changes(p wire.Practice) []CardChange {
	var changes []CardChange
	for _, f := range v.Review.Cards {
		if f.Replacement == "" || (f.Field != "sense" && f.Field != "meaning") {
			continue
		}
		target, err := f.target(p.Lines)
		if err != nil || target == nil {
			continue
		}
		before := target.Meaning
		if f.Field == "sense" {
			before = target.Sense
		}
		changes = append(changes, CardChange{*f.Line, target.Start, p.Lines[*f.Line].Text, target.Surface, f.Field, before, f.Replacement})
	}
	return changes
}

func (c CardChange) ReversedBy(next CardChange) bool {
	c.Before, c.After = c.After, c.Before
	return c == next
}
