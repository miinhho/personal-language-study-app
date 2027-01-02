package wire

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
)

func LineGlyphs(lang, text string) []Glyph {
	if lang != "ja" {
		return nil
	}
	var result []Glyph
	offset := 0
	for _, r := range text {
		if unicode.Is(unicode.Han, r) && unicode.Is(unicode.Ideographic, r) {
			result = append(result, Glyph{offset, string(r)})
		}
		offset += utf16.RuneLen(r)
	}
	return result
}

func CardGlyphs(lang string, u Usage) []string {
	var result []string
	for _, g := range LineGlyphs(lang, u.Surface+u.Lemma) {
		if !slices.Contains(result, g.Glyph) {
			result = append(result, g.Glyph)
		}
	}
	return result
}

// Study parallels the immutable source, keeping derived material out of
// event identity. The same occurrence on another line can sound different.
type Study struct {
	Lines []StudyLine `json:"lines"`
}
type StudyLine struct {
	Pieces []Piece     `json:"pieces"`
	Uses   []StudyItem `json:"uses"`
	Chunks []StudyItem `json:"chunks"`
	Glyphs []Glyph     `json:"glyphs"`
}
type Glyph struct {
	Start int    `json:"start"`
	Glyph string `json:"glyph"`
}
type StudyItem struct {
	Start        int      `json:"start"`
	End          int      `json:"end"`
	Sense        string   `json:"sense"`
	BaseMeaning  string   `json:"baseMeaning"`
	Reading      string   `json:"reading"`
	LemmaReading string   `json:"lemmaReading"`
	Glyphs       []string `json:"glyphs"`
}
type Piece struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

func (s Study) validate(p Practice) error {
	if len(s.Lines) != len(p.Lines) {
		return fmt.Errorf("study line count mismatch")
	}
	for i, row := range s.Lines {
		line := p.Lines[i]
		if len(row.Pieces) > 0 && !line.ValidPieces(p.Lang, row.Pieces) || !slices.Equal(row.Glyphs, LineGlyphs(p.Lang, line.Text)) || len(row.Uses) != len(line.Uses) || len(row.Chunks) != len(line.Chunks) {
			return fmt.Errorf("line %d: inconsistent study data", i+1)
		}
		for j, item := range row.Uses {
			if item.BaseMeaning == "" || !item.matches(p.Lang, line, line.Uses[j]) {
				return fmt.Errorf("line %d: invalid study use %d", i+1, j)
			}
		}
		for j, item := range row.Chunks {
			if item.BaseMeaning != "" || !item.matches(p.Lang, line, line.Chunks[j]) {
				return fmt.Errorf("line %d: invalid study chunk %d", i+1, j)
			}
		}
	}
	return nil
}
func (item StudyItem) matches(lang string, line Line, u Usage) bool {
	if item.Start != u.Start || item.End != u.End || item.Sense != u.Sense ||
		!slices.Equal(item.Glyphs, CardGlyphs(lang, u)) ||
		u.BaseMeaning != "" && item.BaseMeaning != u.BaseMeaning ||
		item.BaseMeaning != "" && !strings.ContainsFunc(item.BaseMeaning, func(r rune) bool { return unicode.Is(unicode.Hangul, r) }) {
		return false
	}
	if lang == "en" && (item.Reading != "" || item.LemmaReading != "") {
		return false
	}
	if lang == "ja" && (item.Reading != line.ReadingFor(u) || strings.HasPrefix(u.Sense, "chunk:") && item.LemmaReading != item.Reading) {
		return false
	}
	return true
}

// ProtectedCards includes Japanese phrases. English phrases can overlap
// across word boundaries, so only a selected phrase joins adjacent pieces.
func (l Line) ProtectedCards(lang string) []Usage {
	if lang == "ja" {
		return slices.Concat(l.Uses, l.Chunks)
	}
	return l.Uses
}

func (l Line) ValidPieces(lang string, pieces []Piece) bool {
	units := utf16.Encode([]rune(l.Text))
	content := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	cursor := 0
	var first string
	different := false
	for _, piece := range pieces {
		if piece.Start < cursor || piece.End <= piece.Start || piece.End > len(units) ||
			units[piece.Start] >= 0xdc00 && units[piece.Start] <= 0xdfff ||
			piece.End < len(units) && units[piece.End] >= 0xdc00 && units[piece.End] <= 0xdfff {
			return false
		}
		value := string(utf16.Decode(units[piece.Start:piece.End]))
		if strings.ContainsFunc(string(utf16.Decode(units[cursor:piece.Start])), content) || !strings.ContainsFunc(value, content) {
			return false
		}
		if first == "" {
			first = value
		}
		different = different || first != value
		cursor = piece.End
	}
	if !different || strings.ContainsFunc(string(utf16.Decode(units[cursor:])), content) {
		return false
	}
	for _, u := range l.ProtectedCards(lang) {
		if !slices.ContainsFunc(pieces, func(p Piece) bool { return p.Start <= u.Start && p.End >= u.End }) {
			return false
		}
	}
	for _, r := range l.Ruby {
		if !slices.ContainsFunc(pieces, func(p Piece) bool { return p.Start <= r.Start && p.End >= r.End }) {
			return false
		}
	}
	return true
}
