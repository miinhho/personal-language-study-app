package generator

import (
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// A quote is tied to one occurrence. It is never a dictionary sense, even
// when it surrounds a separately verified dictionary annotation.
func (s suggestions) proposeChunks(p wire.Practice, raw []byte) {
	var quotes []chunkQuote
	if json.Unmarshal(raw, &quotes) == nil {
		s.addQuotes(p, quotes)
	}
}

type chunkQuote struct {
	Line    *int   `json:"line"`
	Surface string `json:"surface"`
	Meaning string `json:"meaning"`
}

func (s suggestions) addQuotes(p wire.Practice, quotes []chunkQuote) {
	count := make([]int, len(p.Lines))
	for _, q := range quotes {
		if q.Line == nil || *q.Line < 0 || *q.Line >= len(p.Lines) || !releaseKorean(q.Meaning) || utf8.RuneCountInString(q.Meaning) > 80 {
			continue
		}
		i := *q.Line
		if count[i] >= 8 {
			continue
		}
		text := p.Lines[i].Text
		if q.Surface != strings.TrimSpace(q.Surface) || utf8.RuneCountInString(q.Surface) > 80 || strings.ContainsFunc(q.Surface, unicode.IsControl) {
			continue
		}
		start, end, err := uniqueSurfaceRange(text, q.Surface)
		if err != nil {
			continue
		}
		if p.Lang == "en" && (len(englishSpanWord.FindAllStringIndex(q.Surface, 2)) < 2 || !englishUsageBoundary(text, start, end)) {
			continue
		}
		if p.Lang == "ja" && (utf8.RuneCountInString(q.Surface) < 3 || !contains(q.Surface, unicode.Hiragana, unicode.Katakana, unicode.Han)) {
			continue
		}
		// A short complete learner move can be the reusable expression.
		// Do not turn every partner line into a duplicate sentence card.
		if !p.Lines[i].Mine && strings.Trim(text, " .!?…。、！？") == strings.Trim(q.Surface, " .!?…。、！？") {
			continue
		}
		u := wire.Usage{Start: start, End: end, Surface: q.Surface, Lemma: q.Surface, Meaning: q.Meaning, Sense: fmt.Sprintf("chunk:%s:%d:%d:%d", p.ID, i, start, end)}
		if duplicateRange(p.Lines[i].Uses, start, end) || slices.ContainsFunc(s[p.ID], func(c spanCandidate) bool {
			return strings.HasPrefix(c.Usage.Sense, "chunk:") && c.Line == i && c.Usage.Start == start && c.Usage.End == end
		}) {
			continue
		}
		s[p.ID] = append(s[p.ID], spanCandidate{i, u, "contextual phrase", "contextual phrase", ""})
		count[i]++
	}
}

func duplicateRange(uses []wire.Usage, start, end int) bool {
	for _, u := range uses {
		if u.Start == start && u.End == end {
			return true
		}
	}
	return false
}
