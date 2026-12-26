package generator

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestEnrichRetainsApprovedPhraseWhenDictionaryProofFails(t *testing.T) {
	lex, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer lex.Close()
	if _, err := lex.Exec(`CREATE TABLE senses(id,lang,lemma,gloss);
		CREATE TABLE forms(lemma,sense);
		CREATE TABLE usage_hints(sense,part_of_speech);
		INSERT INTO senses VALUES ('bank','en','bank on','to rely on someone');
		INSERT INTO usage_hints VALUES ('bank','verb');`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ corrected, dictionaryOK, phraseOK bool }{
		{false, false, true}, {false, true, true},
		{true, false, true}, {true, true, true}, {true, false, false},
	} {
		t.Run(fmt.Sprint(tc), func(t *testing.T) {
			p := wire.Practice{
				ID: "p", Lang: "en", Title: "Help", Category: "friends",
				Situation: "Asking for help", CreatedAt: 1,
				Lines: []wire.Line{
					{Mine: true, Text: "You can bank on me.", Translation: "저를 믿으셔도 돼요.", Uses: []wire.Usage{}},
					{Text: "Sure.", Translation: "물론이죠.", Uses: []wire.Usage{
						{Start: 0, End: 4, Surface: "Sure", Lemma: "sure", Sense: "sure", Meaning: "물론"},
					}},
				},
			}
			translations := map[int]any{}
			for i := range boundaryOptions(p.Lines[0], 0, p.Lang, 0) {
				translations[i] = nil
			}
			values, err := json.Marshal(translations)
			if err != nil {
				t.Fatal(err)
			}
			calls := 0
			source := StockSource{Annotate: func(_ context.Context, prompt string) (string, error) {
				calls++
				switch calls {
				case 1:
					if tc.corrected {
						return `{"index":0,"translations":` + string(values) + `,"add":[{"line":0,"surface":"bank on","definition":"to rely on someone","meaning":"의지하다"}],"chunks":[{"line":0,"surface":"bank on","meaning":"은행에 맡기다"}]}`, nil
					}
					return `{"index":0,"translations":` + string(values) +
						`,"add":[{"line":0,"surface":"bank on","definition":"to rely on someone","meaning":"의지하다"}],` +
						`"chunks":[{"line":0,"surface":"bank on","meaning":"믿고 의지하다"}]}`, nil
				case 2:
					if strings.Contains(prompt, "to rely on someone") || strings.Contains(prompt, `"pos":"verb"`) {
						t.Fatal("referent review leaked dictionary evidence")
					}
					if tc.corrected {
						return `{"index":0,"keep":[{"test":"누군가를 믿고 의지하는 동사","option":0,"line":0,"surface":"bank on","meaning":"의지하다"}],"repairs":[{"option":1,"line":0,"surface":"bank on","meaning":"믿고 의지하다"}]}`, nil
					}
					return `{"index":0,"keep":[{"test":"누군가를 믿고 의지하는 동사","option":0,"line":0,"surface":"bank on","meaning":"의지하다"},` +
						`{"option":1,"line":0,"surface":"bank on","meaning":"믿고 의지하다"}]}`, nil
				case 3:
					if !strings.Contains(prompt, "to rely on someone") || !strings.Contains(prompt, `"referent":"누군가를 믿고 의지하는 동사"`) {
						t.Fatal("missing bilingual review")
					}
					if tc.corrected {
						if !strings.Contains(prompt, "믿고 의지하다") {
							t.Fatal("corrected phrase missing independent review")
						}
						var votes []string
						if tc.phraseOK {
							votes = append(votes, `{"test":"누군가를 믿고 의지한다.","option":0,"line":0,"surface":"bank on","meaning":"믿고 의지하다"}`)
						}
						if tc.dictionaryOK {
							votes = append(votes, `{"test":"의지하는 행동을 가리키는 동사다.","option":1,"line":0,"surface":"bank on","meaning":"의지하다"}`)
						}
						return `{"index":0,"keep":[` + strings.Join(votes, ",") + `]}`, nil
					}
					if tc.dictionaryOK {
						return `{"index":0,"keep":[{"test":"의지하는 행동을 가리키는 동사다.","option":0,"line":0,"surface":"bank on","meaning":"의지하다"}]}`, nil
					}
					return `{"index":0,"keep":[]}`, nil
				default:
					t.Fatal("unexpected review")
					return "", nil
				}
			}}
			run := source.session(nil, "en", "test")
			items := []wire.Practice{p}
			if err := run.enrich(t.Context(), lex, items); err != nil || calls != 3 {
				t.Fatalf("enrich: %v, calls %d", err, calls)
			}
			line := items[0].Lines[0]
			if tc.dictionaryOK {
				if len(line.Uses) != 1 || len(line.Chunks) != 0 || line.Uses[0].Sense != "bank" {
					t.Fatalf("expected dictionary only: %+v", line)
				}
			} else if !tc.phraseOK {
				if len(line.Uses) != 0 || len(line.Chunks) != 0 {
					t.Fatalf("expected no approved annotation: %+v", line)
				}
			} else if len(line.Uses) != 0 || len(line.Chunks) != 1 || line.Chunks[0].Meaning != "믿고 의지하다" {
				t.Fatalf("expected approved phrase only: %+v", line)
			}
			if err := items[0].Validate(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestContextualFallbackRequiresUniqueFirstProof(t *testing.T) {
	items := []wire.Practice{{ID: "p"}}
	options := []spanCandidate{
		{Usage: wire.Usage{End: 7, Surface: "bank on", Sense: "dict", Meaning: "의지하다"}},
		{Usage: wire.Usage{End: 7, Surface: "bank on", Sense: "chunk:p", Meaning: "믿다"}},
		{Usage: wire.Usage{End: 7, Surface: "bank on", Sense: "chunk:q", Meaning: "기대다"}},
	}
	for _, votes := range []string{
		`{"test":"누군가를 믿고 의지하는 동사","option":0,"line":0,"surface":"bank on","meaning":"의지하다"},{"option":1,"line":0,"surface":"bank on","meaning":"믿다"},{"option":2,"line":0,"surface":"bank on","meaning":"기대다"}`,
		`{"option":2,"line":0,"surface":"bank on","meaning":"기대다"},{"option":1,"line":0,"surface":"bank on","meaning":"믿다"},{"test":"누군가를 믿고 의지하는 동사","option":0,"line":0,"surface":"bank on","meaning":"의지하다"}`,
	} {
		s := suggestions{"p": append([]spanCandidate(nil), options...)}
		_, fallback := s.confirmWithFallback(items, `{"index":0,"keep":[`+votes+`]}`)
		if len(fallback["p"]) != 0 {
			t.Fatalf("ambiguous phrase was retained: %+v", fallback)
		}
	}
	s := suggestions{"p": append([]spanCandidate(nil), options...)}
	const row = `{"index":0,"keep":[{"test":"누군가를 믿고 의지하는 동사","option":0,"line":0,"surface":"bank on","meaning":"의지하다"},{"option":1,"line":0,"surface":"bank on","meaning":"믿다"}]}`
	_, fallback := s.confirmWithFallback(items, row+"\n"+row)
	if len(s) != 0 || len(fallback) != 0 {
		t.Fatalf("duplicate dialogue retained an approval: %v %v", s, fallback)
	}
}

func TestCorrectedFallbackRequiresUnambiguousMeaning(t *testing.T) {
	items := []wire.Practice{{ID: "p"}}
	options := []spanCandidate{
		{Usage: wire.Usage{End: 7, Surface: "bank on", Sense: "dict", Meaning: "의지하다"}},
		{Usage: wire.Usage{End: 7, Surface: "bank on", Sense: "chunk:p", Meaning: "믿다"}},
	}
	const dict = `{"test":"의지하는 행동이다.","option":0,"line":0,"surface":"bank on","meaning":"의지하다"}`
	const phrase = `{"option":1,"line":0,"surface":"bank on","meaning":"믿다"}`
	for _, tc := range []struct {
		keep, fixes string
		want        int
	}{
		{dict, `{"option":1,"line":0,"surface":"bank on","meaning":"믿고 의지하다"}`, 1},
		{dict, `{"option":1,"line":0,"surface":"bank on","meaning":"믿다."}`, 1},
		{dict, `{"option":1,"line":0,"surface":"bank on","meaning":"믿다"},{"option":1,"line":0,"surface":"bank on","meaning":"기대다"}`, 0},
		{dict + `,` + phrase, `{"option":1,"line":0,"surface":"bank on","meaning":"기대다"}`, 0},
	} {
		s := suggestions{"p": append([]spanCandidate(nil), options...)}
		repairs, fallbacks := s.confirmWithFallback(items, `{"index":0,"keep":[`+tc.keep+`],"repairs":[`+tc.fixes+`]}`)
		if len(s["p"]) != 1 || len(repairs["p"]) != tc.want || len(fallbacks["p"]) != 0 {
			t.Fatalf("unexpected candidates: accepted %v, repairs %v, fallbacks %v", s, repairs, fallbacks)
		}
	}
	s := suggestions{"p": append([]spanCandidate(nil), options...)}
	repairs, _ := s.confirmWithFallback(items, `{"index":0,"keep":[],"repairs":[{"option":1,"line":0,"surface":"bank on","meaning":"믿다."}]}`)
	if len(repairs["p"]) != 1 || repairs["p"][0].Usage.Meaning != "믿다." || len(s["p"]) != 0 {
		t.Fatalf("punctuation repair must receive one independent proof: %v %v", repairs, s)
	}
}
