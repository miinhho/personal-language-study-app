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

// WordHint suggests an occurrence to check. A morphological base form
// alone does not establish a sense.
type WordHint struct {
	Line    int    `json:"line"`
	Start   int    `json:"start"`
	Surface string `json:"surface"`
	Lemma   string `json:"lemma,omitempty"`
}

var japanese = sync.OnceValues(func() (*tokenizer.Tokenizer, error) {
	return tokenizer.New(ipa.Dict(), tokenizer.OmitBosEos())
})
var englishWord = regexp.MustCompile(`[\p{Latin}]+(?:['’][\p{Latin}]+)*`)

func missingWords(ctx context.Context, db *sql.DB, lang string, lines []wire.Line) ([]WordHint, error) {
	var missing []WordHint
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
			// A selectable word must end at both a token boundary and a
			// reading boundary. Do not suggest fragments of one ruby group.
			start, ruby := -1, 0
			content := false
			tokens := t.Tokenize(l.Text)
			for j, tok := range tokens {
				if start < 0 {
					start = tok.Position
				}
				pos := tok.POS()
				if len(pos) != 0 {
					switch pos[0] {
					case "名詞", "動詞", "形容詞", "副詞":
						content = true
					}
				}
				end := tok.Position + len(tok.Surface)
				for ruby < len(l.Ruby) && l.Ruby[ruby].End <= offsets[end] {
					ruby++
				}
				if ruby < len(l.Ruby) && l.Ruby[ruby].Start < offsets[end] {
					continue
				}
				if content {
					var base string
					if start == tok.Position {
						base, _ = tok.BaseForm()
					}
					// Kagome can split 入れない into 入れ and an auxiliary. Only
					// suggest a longer range if the dictionary covers that exact form.
					if db != nil && len(pos) > 0 && (pos[0] == "動詞" || pos[0] == "形容詞") {
						for _, next := range tokens[j+1:] {
							parts := next.POS()
							if len(parts) == 0 || parts[0] != "助動詞" {
								break
							}
							candidate := next.Position + len(next.Surface)
							senses, err := lexicon.LemmaSenses(ctx, db, lang, l.Text[start:candidate], 0)
							if err != nil {
								return nil, err
							}
							if len(senses) > 0 {
								end, base = candidate, commonLemma(senses)
							}
						}
					}
					if !covered(start, end) {
						missing = append(missing, WordHint{i + 1, offsets[start], l.Text[start:end], base})
					}
				}
				start, content = -1, false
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
			lemma := commonLemma(senses)
			missing = append(missing, WordHint{i + 1, offsets[m[0]], surface, lemma})
		}
	}
	return missing, nil
}

func commonLemma(senses []lexicon.Sense) string {
	lemma := senses[0].Lemma
	for _, s := range senses[1:] {
		if s.Lemma != lemma {
			return ""
		}
	}
	return lemma
}
