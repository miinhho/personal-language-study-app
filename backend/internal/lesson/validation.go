package lesson

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/miinhho/personal-language-study-app/backend/internal/lexicon"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func Korean(s string) bool {
	return utf8.ValidString(s) && strings.TrimSpace(s) == s &&
		!strings.ContainsAny(s, "\r\n") && strings.ContainsFunc(s, func(r rune) bool { return unicode.Is(unicode.Hangul, r) })
}

func Kana(s string) bool {
	found := false
	for _, r := range s {
		switch {
		case unicode.In(r, unicode.Hiragana, unicode.Katakana):
			found = true
		case unicode.IsPunct(r), unicode.IsSpace(r), strings.ContainsRune("ーｰﾞﾟ\u3099\u309a〜～", r):
		default:
			return false
		}
	}
	return found
}

func CheckDictionary(ctx context.Context, lex *sql.DB, lang, path string, u wire.Usage) error {
	if u.BaseMeaning != "" && !Korean(u.BaseMeaning) {
		return Invalid(path+".baseMeaning", "provide the Korean dictionary meaning for the selected sense")
	}
	if !Korean(u.Meaning) || strings.TrimSpace(u.Lemma) != u.Lemma || u.Lemma == "" ||
		strings.TrimSpace(u.Sense) != u.Sense || u.Sense == "" || strings.HasPrefix(u.Sense, "chunk:") {
		return Invalid(path, "provide a dictionary lemma, sense ID and Korean meaning")
	}
	valid, err := lexicon.ValidSurface(ctx, lex, lang, u.Sense, u.Lemma, u.Surface)
	if err != nil {
		return fmt.Errorf("%s: dictionary lookup: %w", path, err)
	}
	if !valid {
		choices, err := lexicon.LemmaSenses(ctx, lex, lang, u.Surface, 0)
		if err != nil {
			return fmt.Errorf("find replacement senses: %w", err)
		}
		var hints strings.Builder
		for _, choice := range choices[:min(5, len(choices))] {
			fmt.Fprintf(&hints, "\n%q %q %q", choice.ID, choice.Lemma, choice.Gloss)
		}
		return Invalid(path, "dictionary does not verify %q as %q for sense %q. Look up the actual surface, not just the base lemma. If unsupported, keep the entire expression as a contextual chunk and annotate another attested word on a learner turn. Surface lookup candidates (verify context):%s", u.Surface, u.Lemma, u.Sense, hints.String())
	}
	return nil
}

func sortUses(usages []wire.Usage) {
	slices.SortFunc(usages, func(a, b wire.Usage) int {
		if a.Start != b.Start {
			return a.Start - b.Start
		}
		return b.End - a.End
	})
}

func (c Draft) Practice(ctx context.Context, lex *sql.DB, lang, id string, createdAt int64, category string) (wire.Practice, error) {
	return c.practice(ctx, lex, lang, id, createdAt, category, false)
}

// ExistingPractice preserves approved checkpoints and older cards during enrichment.
// Publication checks new cards against the original when saving an enriched edition.
func (c Draft) ExistingPractice(ctx context.Context, lex *sql.DB, lang, id string, createdAt int64, category string) (wire.Practice, error) {
	return c.practice(ctx, lex, lang, id, createdAt, category, true)
}

func (c Draft) practice(ctx context.Context, lex *sql.DB, lang, id string, createdAt int64, category string, existing bool) (wire.Practice, error) {
	p := wire.Practice{ID: id, Lang: lang, Tags: c.Tags, Title: c.Title, Category: c.Category, Situation: c.Situation, CreatedAt: createdAt}
	if lang != "en" && lang != "ja" {
		return p, Invalid("lang", "expected en or ja")
	}
	if len(c.Lines) < 2 || len(c.Lines) > 8 {
		return p, Invalid("lines", "expected 2–8 lines")
	}
	// Report independent defects to the editor together,
	// but propagate database failures to the caller.
	var issues []error
	if !Korean(c.Title) {
		issues = append(issues, Invalid("title", "write the title in Korean"))
	}
	for i, tag := range c.Tags {
		if !Korean(tag) {
			issues = append(issues, Invalid(fmt.Sprintf("tags[%d]", i), "use a Korean topic for search"))
		}
	}
	if !Korean(c.Situation) {
		issues = append(issues, Invalid("situation", "write the introduction in Korean"))
	}
	if c.Category != category || !slices.Contains(Categories(), category) {
		issues = append(issues, Invalid("category", "expected assigned category %q", category))
	}
	legacyReading := existing && c.Lines[0].Annotated == ""
	var learnerUse, learnerChunk bool
	for i, l := range c.Lines {
		path := fmt.Sprintf("line %d", i+1)
		if !Korean(l.Translation) {
			issues = append(issues, Invalid(path+".translation", "provide a Korean translation"))
		}
		learnerUse = learnerUse || l.Mine && len(l.Uses) > 0
		learnerChunk = learnerChunk || l.Mine && len(l.Chunks) > 0
		if strings.TrimSpace(l.Text) == "" || !utf8.ValidString(l.Text) {
			issues = append(issues, Invalid(path+".text", "provide the original utterance"))
			p.Lines = append(p.Lines, wire.Line{})
			continue
		}
		line := wire.Line{Mine: l.Mine, Text: l.Text, Translation: l.Translation, Reading: l.Reading, Uses: []wire.Usage{}}
		type span struct{ start, end int }
		seen := make(map[span]string)
		for j, u := range l.Uses {
			up := fmt.Sprintf("%s.uses[%d]", path, j)
			start, end, err := CardRange(lang, l.Text, u.Surface, u.Start)
			if err != nil {
				issues = append(issues, quoteError(up, l.Text, u.Surface, err))
				continue
			}
			// Report a duplicate quote even if the dictionary link also needs repair.
			seen[span{start, end}] = up
			use := wire.Usage{Start: start, End: end, Surface: u.Surface, Lemma: u.Lemma, Sense: u.Sense, Meaning: u.Meaning, BaseMeaning: u.BaseMeaning}
			if err := CheckDictionary(ctx, lex, lang, up, use); err != nil {
				var defect *Defect
				if !errors.As(err, &defect) {
					return wire.Practice{}, err
				}
				issues = append(issues, defect)
				continue
			}
			if !existing && use.BaseMeaning == "" {
				issues = append(issues, Invalid(up+".baseMeaning", "supply the Korean dictionary meaning for %q", use.Surface))
			}
			line.Uses = append(line.Uses, use)
		}
		sortUses(line.Uses)
		for j, u := range line.Uses {
			if j > 0 && u.Start < line.Uses[j-1].End {
				issues = append(issues, Invalid(path+".uses", "%q overlaps %q. Choose one dictionary entry for the same text", u.Surface, line.Uses[j-1].Surface))
			}
		}
		if len(l.Chunks) > 8 {
			issues = append(issues, Invalid(path+".chunks", "keep at most eight distinct phrases"))
		}
		for j, chunk := range l.Chunks {
			cp := fmt.Sprintf("%s.chunks[%d]", path, j)
			if !Korean(chunk.Meaning) {
				issues = append(issues, Invalid(cp+".meaning", "provide a Korean contextual meaning"))
			}
			start, end, quoted, err := PhraseRange(lang, l.Text, chunk.Surface, chunk.Start)
			if err != nil {
				issues = append(issues, quoteError(cp, l.Text, chunk.Surface, err))
				continue
			}
			if other := seen[span{start, end}]; other != "" {
				issues = append(issues, Invalid(cp+".surface", "%q duplicates %s. Keep one card for this exact range. Preserve a correct existing card over an unsupported addition", quoted, other))
				continue
			}
			seen[span{start, end}] = cp
			line.Chunks = append(line.Chunks, wire.Usage{Start: start, End: end, Surface: quoted, Lemma: quoted,
				Sense: wire.ChunkSense(id, i, start, end), Meaning: chunk.Meaning})
		}
		sortUses(line.Chunks)
		if err := l.resolveReading(ctx, lex, lang, path, legacyReading, &line); err != nil {
			var defect *Defect
			if !errors.As(err, &defect) {
				return wire.Practice{}, err
			}
			issues = append(issues, err)
		}
		p.Lines = append(p.Lines, line)
	}
	if !learnerUse || !learnerChunk {
		issues = append(issues, Invalid("lines", "include at least one dictionary use and one contextual chunk on learner turns"))
	}
	if len(issues) != 0 {
		// Keep the resolved evidence for the editor. An error always blocks publication.
		return p, errors.Join(issues...)
	}
	if err := p.Validate(); err != nil {
		return p, &Defect{Path: "practice", Err: err}
	}
	return p, nil
}

func quoteError(path, text, surface string, err error) error {
	return Invalid(path+".surface", "%v: %q in %q. Copy an exact span from this utterance, without placeholders, and match its Korean meaning", err, surface, text)
}
