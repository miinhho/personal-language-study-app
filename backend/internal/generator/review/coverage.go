package review

import (
	"context"
	"database/sql"
	"regexp"
	"sync"
	"unicode/utf16"

	"github.com/ikawaha/kagome-dict/ipa"
	"github.com/ikawaha/kagome/v2/tokenizer"
	"github.com/miinhho/personal-language-study-app/backend/internal/lexicon"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// These are prompts to check a particular occurrence, never automatic
// translations. A morphological base form alone does not establish a sense.
type missingWord struct {
	Line    int    `json:"line"`
	Start   int    `json:"start"`
	Surface string `json:"surface"`
	Lemma   string `json:"lemma,omitempty"`
}

var japanese = sync.OnceValues(func() (*tokenizer.Tokenizer, error) {
	return tokenizer.New(ipa.Dict(), tokenizer.OmitBosEos())
})
var englishWord = regexp.MustCompile(`[\p{Latin}]+(?:['’][\p{Latin}]+)*`)

func missingWords(ctx context.Context, db *sql.DB, lang string, lines []wire.Line) ([]missingWord, error) {
	var missing []missingWord
	for i, l := range lines {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// Both tokenizers locate bytes. The app and card ranges use UTF-16.
		offsets := make(map[int]int)
		units := 0
		for pos, r := range l.Text {
			offsets[pos] = units
			units += utf16.RuneLen(r)
		}
		offsets[len(l.Text)] = units
		covered := func(lo, hi int) bool {
			for _, u := range l.Uses {
				if u.Start <= offsets[lo] && offsets[hi] <= u.End {
					return true
				}
			}
			for _, c := range l.Chunks {
				if c.Start == offsets[lo] && offsets[hi] == c.End {
					return true
				}
			}
			return false
		}
		if lang == "ja" {
			t, err := japanese()
			if err != nil {
				return nil, err
			}
			for _, tok := range t.Tokenize(l.Text) {
				pos := tok.POS()
				if len(pos) == 0 || covered(tok.Position, tok.Position+len(tok.Surface)) {
					continue
				}
				switch pos[0] {
				case "名詞", "動詞", "形容詞", "副詞":
					base, _ := tok.BaseForm()
					missing = append(missing, missingWord{i + 1, offsets[tok.Position], tok.Surface, base})
				}
			}
			continue
		}
		for _, m := range englishWord.FindAllStringIndex(l.Text, -1) {
			if covered(m[0], m[1]) {
				continue
			}
			surface := l.Text[m[0]:m[1]]
			senses, err := lexicon.LemmaSenses(ctx, db, lang, surface, 0)
			if err != nil {
				return nil, err
			}
			if len(senses) == 0 {
				continue
			}
			lemma := senses[0].Lemma
			for _, s := range senses[1:] {
				if s.Lemma != lemma {
					lemma = ""
					break
				}
			}
			missing = append(missing, missingWord{i + 1, offsets[m[0]], surface, lemma})
		}
	}
	return missing, nil
}
