package study

import (
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/miinhho/personal-language-study-app/backend/internal/lexicon"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// sentence starts with word boundaries, then removes every cut inside
// a known group. Overlapping annotations therefore remain together.
func sentence(lang string, l wire.Line) ([]wire.Piece, error) {
	units := utf16.Encode([]rune(l.Text))
	cuts := make([]bool, len(units)+1)
	offset := 0
	if lang == "ja" {
		tokenizer, err := lexicon.JapaneseTokenizer()
		if err != nil {
			return nil, err
		}
		prefix := false
		remaining := l.Text
		for _, token := range tokenizer.Tokenize(l.Text) {
			var ok bool
			remaining, ok = strings.CutPrefix(remaining, token.Surface)
			if !ok {
				return nil, nil
			}
			pos := token.POS()
			if len(pos) > 0 {
				switch pos[0] {
				case "助詞", "助動詞", "記号":
				default:
					cuts[offset] = !prefix && (len(pos) < 2 || pos[1] != "非自立" && pos[1] != "接尾")
				}
				prefix = pos[0] == "接頭詞"
			}
			offset += len(utf16.Encode([]rune(token.Surface)))
		}
		if offset != len(units) {
			return nil, nil
		}
	} else {
		for _, r := range l.Text {
			offset += utf16.RuneLen(r)
			if unicode.IsSpace(r) {
				cuts[offset] = true
			}
		}
	}
	for _, card := range l.ProtectedCards(lang) {
		clear(cuts[card.Start+1 : card.End])
	}
	for _, r := range l.Ruby {
		clear(cuts[r.Start+1 : r.End])
	}
	cuts[len(units)] = true
	var pieces []wire.Piece
	start := 0
	for end, cut := range cuts {
		if !cut {
			continue
		}
		hi := end
		for start < hi && unicode.IsSpace(rune(units[start])) {
			start++
		}
		for hi > start && unicode.IsSpace(rune(units[hi-1])) {
			hi--
		}
		value := string(utf16.Decode(units[start:hi]))
		if strings.ContainsFunc(value, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			pieces = append(pieces, wire.Piece{Start: start, End: hi})
		}
		start = end
	}
	if !l.ValidPieces(lang, pieces) {
		return nil, nil
	}
	return pieces, nil
}
