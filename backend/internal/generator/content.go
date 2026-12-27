package generator

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// Content is the complete learner-facing material authored by the agent.
type Content struct {
	Tags      []string      `json:"tags,omitempty"`
	Title     string        `json:"title"`
	Category  string        `json:"category"`
	Situation string        `json:"situation"`
	Lines     []ContentLine `json:"lines"`
}

type ContentLine struct {
	Mine        bool           `json:"mine"`
	Text        string         `json:"text"`
	Translation string         `json:"translation"`
	Reading     string         `json:"reading,omitempty"`
	Uses        []ContentUse   `json:"uses"`
	Chunks      []ContentChunk `json:"chunks"`
}

type ContentUse struct {
	Surface string `json:"surface"`
	Lemma   string `json:"lemma"`
	Sense   string `json:"sense"`
	Meaning string `json:"meaning"`
	Start   *int   `json:"start,omitempty"`
}

type ContentChunk struct {
	Surface string `json:"surface"`
	Meaning string `json:"meaning"`
	Start   *int   `json:"start,omitempty"`
}

// ContentError identifies the field that needs correction.
type ContentError struct {
	Path string
	Err  error
}

func (e *ContentError) Error() string { return e.Path + ": " + e.Err.Error() }
func (e *ContentError) Unwrap() error { return e.Err }

func contentError(path, format string, args ...any) error {
	return &ContentError{Path: path, Err: fmt.Errorf(format, args...)}
}

// A missing speaker is different from the other speaker (mine=false).
func (l *ContentLine) UnmarshalJSON(data []byte) error {
	var raw struct {
		Mine        *bool          `json:"mine"`
		Text        string         `json:"text"`
		Translation string         `json:"translation"`
		Reading     string         `json:"reading,omitempty"`
		Uses        []ContentUse   `json:"uses"`
		Chunks      []ContentChunk `json:"chunks"`
	}
	if err := json.Unmarshal(data, &raw, json.RejectUnknownMembers(true)); err != nil {
		return err
	}
	if raw.Mine == nil || raw.Uses == nil || raw.Chunks == nil {
		return errors.New("mine, uses and chunks must be specified")
	}
	*l = ContentLine{*raw.Mine, raw.Text, raw.Translation, raw.Reading, raw.Uses, raw.Chunks}
	return nil
}

func (c *Content) UnmarshalJSON(data []byte) error {
	type plain Content
	var raw plain
	if err := json.Unmarshal(data, &raw, json.RejectUnknownMembers(true)); err != nil {
		return err
	}
	*c = Content(raw)
	return nil
}

func contentKorean(s string) bool {
	return utf8.ValidString(s) && strings.TrimSpace(s) == s &&
		!strings.ContainsAny(s, "\r\n") && strings.ContainsFunc(s, func(r rune) bool { return unicode.Is(unicode.Hangul, r) })
}

func contentKana(s string) bool {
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

// Resolve UTF-16 coordinates without normalizing the quoted speech.
func contentRange(text, surface string, start *int) (int, int, error) {
	if surface == "" || !utf8.ValidString(surface) || !utf8.ValidString(text) || strings.TrimSpace(surface) != surface {
		return 0, 0, errors.New("surface must be a nonempty exact quote")
	}
	units := utf16.Encode([]rune(text))
	quote := utf16.Encode([]rune(surface))
	if start != nil {
		i := *start
		if i < 0 || i > len(units)-len(quote) || !slices.Equal(units[i:i+len(quote)], quote) {
			return 0, 0, errors.New("start does not match the exact UTF-16 quote")
		}
		return i, i + len(quote), nil
	}
	match := -1
	for i := 0; i <= len(units)-len(quote); i++ {
		if slices.Equal(units[i:i+len(quote)], quote) {
			if match >= 0 {
				return 0, 0, errors.New("quote occurs more than once; specify UTF-16 start")
			}
			match = i
		}
	}
	if match < 0 {
		return 0, 0, errors.New("quote does not occur in text")
	}
	return match, match + len(quote), nil
}

// The writer can capitalize a phrase as a standalone card. Resolve only
// unambiguous ASCII case differences without changing the original utterance,
// dictionary words, or any explicit coordinates. Review and store the exact slice.
func phraseRange(text, surface string, start *int) (int, int, string, error) {
	lo, hi, err := contentRange(text, surface, start)
	if err == nil || start != nil {
		return lo, hi, surface, err
	}
	fold := func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}
	lo, hi, err = contentRange(strings.Map(fold, text), strings.Map(fold, surface), nil)
	if err != nil {
		return 0, 0, "", err
	}
	units := utf16.Encode([]rune(text))
	return lo, hi, string(utf16.Decode(units[lo:hi])), nil
}

func contentDictionary(ctx context.Context, lex *sql.DB, lang, path string, u wire.Usage) error {
	if !contentKorean(u.Meaning) || strings.TrimSpace(u.Lemma) != u.Lemma || u.Lemma == "" ||
		strings.TrimSpace(u.Sense) != u.Sense || u.Sense == "" || strings.HasPrefix(u.Sense, "chunk:") {
		return contentError(path, "provide a dictionary lemma, sense ID and Korean meaning")
	}
	valid, err := database.ValidSurface(ctx, lex, lang, u.Sense, u.Lemma, u.Surface)
	if err != nil {
		return fmt.Errorf("%s: dictionary lookup: %w", path, err)
	}
	if !valid {
		choices, err := database.LemmaSenses(ctx, lex, lang, u.Surface, 0)
		if err != nil {
			return fmt.Errorf("find replacement senses: %w", err)
		}
		var hints strings.Builder
		for _, choice := range choices[:min(5, len(choices))] {
			fmt.Fprintf(&hints, "\n%q %q %q", choice.ID, choice.Lemma, choice.Gloss)
		}
		return contentError(path, "dictionary does not verify %q as %q for sense %q. Look up the actual surface, not just the base lemma. If unsupported, keep the entire expression as a contextual chunk and annotate another attested word on a learner turn. Surface lookup candidates (verify context):%s", u.Surface, u.Lemma, u.Sense, hints.String())
	}
	return nil
}

func contentSort(usages []wire.Usage) {
	slices.SortFunc(usages, func(a, b wire.Usage) int {
		if a.Start != b.Start {
			return a.Start - b.Start
		}
		return b.End - a.End
	})
}

func (c Content) practice(ctx context.Context, lex *sql.DB, lang, id string, createdAt int64, category string) (wire.Practice, error) {
	p := wire.Practice{ID: id, Lang: lang, Tags: c.Tags, Title: c.Title, Category: c.Category, Situation: c.Situation, CreatedAt: createdAt}
	if lang != "en" && lang != "ja" {
		return p, contentError("lang", "expected en or ja")
	}
	if len(c.Lines) < 2 || len(c.Lines) > 8 {
		return p, contentError("lines", "expected 2–8 lines")
	}
	// The editor gets one contract repair. Report independent defects together,
	// but never spend that repair on a database failure.
	var issues []error
	if !contentKorean(c.Title) {
		issues = append(issues, contentError("title", "write the title in Korean"))
	}
	for i, tag := range c.Tags {
		if !contentKorean(tag) {
			issues = append(issues, contentError(fmt.Sprintf("tags[%d]", i), "use a Korean topic for search"))
		}
	}
	if !contentKorean(c.Situation) {
		issues = append(issues, contentError("situation", "write the introduction in Korean"))
	}
	if c.Category != category || !slices.Contains(categories(), category) {
		issues = append(issues, contentError("category", "expected assigned category %q", category))
	}
	var learnerUse, learnerChunk bool
	for i, l := range c.Lines {
		path := fmt.Sprintf("lines[%d]", i)
		if !contentKorean(l.Translation) {
			issues = append(issues, contentError(path+".translation", "provide a Korean translation"))
		}
		if (lang == "ja" && !contentKana(l.Reading)) || (lang == "en" && l.Reading != "") {
			issues = append(issues, contentError(path+".reading", "provide a kana reading for Japanese and no reading for English"))
		}
		learnerUse = learnerUse || l.Mine && len(l.Uses) > 0
		learnerChunk = learnerChunk || l.Mine && len(l.Chunks) > 0
		if strings.TrimSpace(l.Text) == "" || !utf8.ValidString(l.Text) {
			issues = append(issues, contentError(path+".text", "provide the original utterance"))
			continue
		}
		line := wire.Line{Mine: l.Mine, Text: l.Text, Translation: l.Translation, Reading: l.Reading, Uses: []wire.Usage{}}
		for j, u := range l.Uses {
			up := fmt.Sprintf("%s.uses[%d]", path, j)
			start, end, err := contentRange(l.Text, u.Surface, u.Start)
			if err != nil {
				issues = append(issues, quoteError(up, l.Text, u.Surface, err))
				continue
			}
			use := wire.Usage{Start: start, End: end, Surface: u.Surface, Lemma: u.Lemma, Sense: u.Sense, Meaning: u.Meaning}
			if err := contentDictionary(ctx, lex, lang, up, use); err != nil {
				var defect *ContentError
				if !errors.As(err, &defect) {
					return wire.Practice{}, err
				}
				issues = append(issues, defect)
				continue
			}
			line.Uses = append(line.Uses, use)
		}
		contentSort(line.Uses)
		type span struct{ start, end int }
		seen := make(map[span]bool)
		for j, u := range line.Uses {
			if j > 0 && u.Start < line.Uses[j-1].End {
				issues = append(issues, contentError(path+".uses", "%q overlaps %q. Choose one dictionary entry for the same text", u.Surface, line.Uses[j-1].Surface))
			}
			seen[span{u.Start, u.End}] = true
		}
		if len(l.Chunks) > 8 {
			issues = append(issues, contentError(path+".chunks", "keep at most eight distinct phrases"))
		}
		for j, chunk := range l.Chunks {
			cp := fmt.Sprintf("%s.chunks[%d]", path, j)
			if !contentKorean(chunk.Meaning) {
				issues = append(issues, contentError(cp+".meaning", "provide a Korean contextual meaning"))
			}
			start, end, quoted, err := phraseRange(l.Text, chunk.Surface, chunk.Start)
			if err != nil {
				issues = append(issues, quoteError(cp, l.Text, chunk.Surface, err))
				continue
			}
			if seen[span{start, end}] {
				issues = append(issues, contentError(cp+".surface", "%q duplicates another card. Choose a different complete phrase from %q", quoted, l.Text))
				continue
			}
			seen[span{start, end}] = true
			line.Chunks = append(line.Chunks, wire.Usage{Start: start, End: end, Surface: quoted, Lemma: quoted,
				Sense: fmt.Sprintf("chunk:%s:%d:%d:%d", id, i, start, end), Meaning: chunk.Meaning})
		}
		contentSort(line.Chunks)
		p.Lines = append(p.Lines, line)
	}
	if !learnerUse || !learnerChunk {
		issues = append(issues, contentError("lines", "include at least one dictionary use and one contextual chunk on learner turns"))
	}
	if len(issues) != 0 {
		return wire.Practice{}, errors.Join(issues...)
	}
	if err := p.Validate(); err != nil {
		return p, &ContentError{Path: "practice", Err: err}
	}
	return p, nil
}

func quoteError(path, text, surface string, err error) error {
	return contentError(path+".surface", "%v: %q in %q. Copy an exact span from this utterance, without placeholders, and match its Korean meaning", err, surface, text)
}

// contentFromPractice removes storage coordinates and synthetic chunk IDs from
// the review projection while keeping exact positions for repeated quotes.
func contentFromPractice(p wire.Practice) Content {
	c := Content{Tags: p.Tags, Title: p.Title, Category: p.Category, Situation: p.Situation}
	for _, line := range p.Lines {
		l := ContentLine{Mine: line.Mine, Text: line.Text, Translation: line.Translation, Reading: line.Reading,
			Uses: []ContentUse{}, Chunks: []ContentChunk{}}
		for _, u := range line.Uses {
			l.Uses = append(l.Uses, ContentUse{Surface: u.Surface, Lemma: u.Lemma, Sense: u.Sense, Meaning: u.Meaning, Start: new(u.Start)})
		}
		for _, chunk := range line.Chunks {
			l.Chunks = append(l.Chunks, ContentChunk{Surface: chunk.Surface, Meaning: chunk.Meaning, Start: new(chunk.Start)})
		}
		c.Lines = append(c.Lines, l)
	}
	return c
}

// Parse imports a complete wire practice. Explicit IDs, timestamps and
// UTF-16 offsets are preserved. Missing IDs and timestamps are assigned for
// older imports that did not include them.
func Parse(ctx context.Context, lex *sql.DB, src io.Reader, requested string) (wire.Practice, error) {
	var p wire.Practice
	const maxBytes = 500_000
	data, err := io.ReadAll(io.LimitReader(src, maxBytes+1))
	if err != nil {
		return p, err
	}
	if len(data) > maxBytes {
		return p, contentError("practice", "input exceeds 500 KB")
	}
	type importUsage struct {
		Start   *int   `json:"start"`
		End     *int   `json:"end"`
		Surface string `json:"surface"`
		Lemma   string `json:"lemma"`
		Sense   string `json:"sense"`
		Meaning string `json:"meaning"`
	}
	type importLine struct {
		Mine        *bool         `json:"mine"`
		Text        string        `json:"text"`
		Translation string        `json:"translation"`
		Reading     string        `json:"reading"`
		Uses        []importUsage `json:"uses"`
		Chunks      []importUsage `json:"chunks"`
	}
	var raw struct {
		ID        string       `json:"id"`
		Lang      string       `json:"lang"`
		Title     string       `json:"title"`
		Category  string       `json:"category"`
		Situation string       `json:"situation"`
		CreatedAt int64        `json:"createdAt"`
		Lines     []importLine `json:"lines"`
		Tags      []string     `json:"tags"`
	}
	if err := json.Unmarshal(data, &raw, json.RejectUnknownMembers(true)); err != nil {
		return p, &ContentError{Path: "practice", Err: err}
	}
	p = wire.Practice{ID: raw.ID, Lang: raw.Lang, Title: raw.Title, Category: raw.Category,
		Situation: raw.Situation, CreatedAt: raw.CreatedAt, Tags: raw.Tags}
	if p.ID == "" {
		p.ID = rand.Text()
	}
	if p.CreatedAt == 0 {
		p.CreatedAt = time.Now().UnixMilli()
	}
	if requested != "" && requested != p.Lang {
		return p, contentError("lang", "expected %q", requested)
	}
	if p.Lang != "en" && p.Lang != "ja" {
		return p, contentError("lang", "expected en or ja")
	}
	if !contentKorean(p.Title) {
		return p, contentError("title", "provide a Korean title")
	}
	if requested != "" && (!contentKorean(p.Situation) || !contentKorean(p.Category)) {
		return p, contentError("metadata", "provide a Korean category and situation")
	}
	if len(raw.Lines) < 2 || len(raw.Lines) > 20 || (requested != "" && (len(raw.Lines) < 4 || len(raw.Lines) > 8)) {
		return p, contentError("lines", "invalid number of lines")
	}
	for i, l := range raw.Lines {
		path := fmt.Sprintf("lines[%d]", i)
		if l.Mine == nil || l.Uses == nil {
			return p, contentError(path, "specify mine and uses")
		}
		if !contentKorean(l.Translation) || (p.Lang == "ja" && !contentKana(l.Reading)) {
			return p, contentError(path, "provide a Korean translation and Japanese kana reading when applicable")
		}
		line := wire.Line{Mine: *l.Mine, Text: l.Text, Translation: l.Translation, Reading: l.Reading, Uses: []wire.Usage{}}
		convert := func(u importUsage, path string, dictionary bool) (wire.Usage, error) {
			if u.Start == nil || u.End == nil {
				return wire.Usage{}, contentError(path, "specify both UTF-16 start and end")
			}
			start, end, err := contentRange(l.Text, u.Surface, u.Start)
			if err != nil || end != *u.End {
				return wire.Usage{}, contentError(path, "range must match the exact UTF-16 quote")
			}
			use := wire.Usage{Start: start, End: end, Surface: u.Surface, Lemma: u.Lemma, Sense: u.Sense, Meaning: u.Meaning}
			if dictionary {
				if err := contentDictionary(ctx, lex, p.Lang, path, use); err != nil {
					return wire.Usage{}, err
				}
			} else if !contentKorean(use.Meaning) {
				return wire.Usage{}, contentError(path, "provide a Korean contextual meaning")
			}
			return use, nil
		}
		for j, u := range l.Uses {
			use, err := convert(u, fmt.Sprintf("%s.uses[%d]", path, j), true)
			if err != nil {
				return p, err
			}
			line.Uses = append(line.Uses, use)
		}
		for j, u := range l.Chunks {
			chunk, err := convert(u, fmt.Sprintf("%s.chunks[%d]", path, j), false)
			if err != nil {
				return p, err
			}
			line.Chunks = append(line.Chunks, chunk)
		}
		p.Lines = append(p.Lines, line)
	}
	if err := p.Validate(); err != nil {
		return p, &ContentError{Path: "practice", Err: err}
	}
	return p, nil
}
