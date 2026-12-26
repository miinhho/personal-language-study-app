package generator

import (
	"context"
	"errors"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestOnlyConfirmedSpansReachThePublishedDialogue(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	const add = `[{"line":2,"surface":"Tram","meaning":"노면전차"}]`
	const vote = `{"option":0,"line":2,"surface":"Tram","meaning":"노면전차"}`
	const keep = "[" + vote + "]"
	for _, tc := range []struct {
		name, add, keep string
		want            int
	}{
		{"confirmed", add, keep, 1},
		{"not confirmed", add, `[]`, 0},

		{"wrong quote", add, strings.Replace(keep, "Tram", "Could", 1), 0},
		{"wrong meaning", add, strings.Replace(keep, "노면전차", "따로", 1), 0},
		{"wrong line", add, strings.Replace(keep, "2", "1", 1), 0},
		{"invalid lexical quote", strings.Replace(add, "Tram", "Bus", 1), keep, 0},
		{"invalid lexical meaning", strings.Replace(add, "노면전차", "tram", 1), keep, 0},
		{"repeated confirmation", add, "[" + vote + "," + vote + "]", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := Parse(ctx, lex, strings.NewReader(draft), "en")
			if err != nil {
				t.Fatal(err)
			}
			p.Lines[2].Text = "Tram?"
			items := []wire.Practice{p}
			proofCalls := 0
			s := StockSource{Request: func(_ context.Context, prompt string) (string, error) {
				if strings.Contains(prompt, "Review data:") {
					return `[{"index":0,"decision":"ok"}]`, nil
				}
				if strings.Contains(prompt, "Build study cards") {
					if !strings.Contains(prompt, `"surface":"Tram"`) || strings.Contains(prompt, `"sense":"tram"`) {
						t.Error("review must see actual form, not database identifiers")
					}
					return `[{"index":0,"decision":"ok","translations":{"0":null},"add":` + tc.add + `}]`, nil
				}
				if strings.Contains(prompt, "Options by dialogue") {
					proofCalls++
					if proofCalls == 2 && strings.HasPrefix(tc.name, "wrong") {
						return `[{"index":0,"keep":[]}]`, nil
					}
					if proofCalls == 2 && tc.want == 1 && !strings.Contains(prompt, "Bilingual context") {
						t.Fatal(prompt)
					}
					keep := tc.keep
					if proofCalls == 2 {
						keep = strings.ReplaceAll(keep, `"option":`, `"test":"노면전차라는 교통수단이다.","option":`)
					}
					return `[{"index":0,"keep":` + keep + `}]`, nil
				}
				if strings.Contains(prompt, "Tram") && strings.Contains(prompt, "노면전차") {
					t.Error("optional proof contaminated release")
				}
				return "[" + acceptedRelease + "]", nil
			}}
			s.Annotate = s.Request
			run := s.session(nil, "en", "test")

			run.indexed = true
			if _, err := run.initialLexical(ctx, lex, items); err != nil {
				t.Fatal(err)
			}
			if len(items[0].Lines[2].Uses) != 0 {
				t.Fatal("unconfirmed proposal changed draft")
			}
			ready, err := run.release(ctx, plan{}, items, nil, nil)
			if err == nil {
				err = run.enrich(ctx, lex, ready)
			}
			if err != nil || len(ready) != 1 {
				t.Fatal(err)
			}
			if (tc.want == 1 || strings.HasPrefix(tc.name, "wrong")) && proofCalls != 2 {
				t.Fatal(proofCalls)
			}
			got := ready[0]
			if !slices.Equal(run.focus[got.ID], []string{"rail"}) {
				t.Fatalf("lookup changed focus %v", run.focus)
			}
			run.assigned[got.ID] = testSceneBrief(got.Category, "rail")
			if payload := run.published(ready)[got.ID]; !strings.Contains(payload, `"focusSenses":["rail"]`) {
				t.Fatal(payload)
			}

			if got.Validate() != nil || got.Lines[0].Uses[0].Sense != "rail" || len(got.Lines[2].Uses) != tc.want {
				t.Fatal(got)
			}
			if tc.want != 0 && got.Lines[2].Uses[0].Sense != "tram" {
				t.Fatal("incorrect dictionary ID")
			}
		})
	}
}

func TestOptionalProofRequiresUniqueApproval(t *testing.T) {
	items := []wire.Practice{{ID: "one"}, {ID: "two"}}
	const a = `{"option":0,"line":1,"surface":"rail","meaning":"철도"}`
	const b = `{"option":1,"line":1,"surface":"rail","meaning":"철도"}`
	const first = `{"index":0,"keep":[` + a + `]}`
	const other = `{"index":1,"keep":[` + a + `]}`
	for _, raw := range []string{"[" + other + "]", `[{"index":0,"keep":[` + a + "," + b + "]}," + other + "]", "[" + first + "," + first + "," + other + "]"} {
		u := wire.Usage{Surface: "rail", Meaning: "철도"}
		s := suggestions{"one": {{Line: 1, Usage: u, Gloss: "a"}, {Line: 1, Usage: u, Gloss: "b"}}, "two": {{Line: 1, Usage: u}}}
		s.confirm(items, raw)
		if len(s["one"]) != 0 || len(s["two"]) != 1 || s["two"][0].Usage != u {
			t.Fatal(s)
		}
	}
}

func TestLexicalDecisionHasOneAuthority(t *testing.T) {
	got, err := CheckReview(`[{"index":1,"decision":"교정: 뜻을 수정하세요."},{"index":0,"decision":"ok"}]`, 2)
	if err != nil || got[0] != "" || got[1] != "교정: 뜻을 수정하세요." {
		t.Fatal(got, err)
	}
	for _, raw := range []string{`[{"index":0,"decision":"ok","accepted":false,"reason":"오류"}]`, `[{"index":0,"decision":""}]`, `[{"index":0,"decision":"true"}]`} {
		if _, err := CheckReview(raw, 1); err == nil {
			t.Errorf("ambiguous verdict %s", raw)
		}
	}
}

func TestOptionPromptStableForCheckpointReuse(t *testing.T) {
	items := []wire.Practice{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	s := suggestions{"a": {{Line: 1}}, "b": {{Line: 2}}, "c": {{Line: 3}}}
	initial := s.prompt(items, "coverage")
	for range 40 {
		if initial != s.prompt(items, "coverage") {
			t.Fatal("option ordering changed checkpoint key")
		}
	}
}

func TestOptionalProofFailureDoesNotReopenAnApprovedDialogue(t *testing.T) {
	calls := 0
	r := StockSource{Request: func(context.Context, string) (string, error) { calls++; return "", errors.New("proof unavailable") }}.session(nil, "en", "proof")

	items := []wire.Practice{{ID: "one", Lang: "en", Lines: []wire.Line{{Text: "Yes."}}}}
	r.source.Annotate = r.source.Request
	lex := lexicon(t)
	short, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	for _, ctx := range []context.Context{short, t.Context()} {
		if err := r.enrich(ctx, lex, items); err == nil || len(items[0].Lines[0].Uses) > 0 {
			t.Fatal(err, items)
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
}

func TestApprovalJoinsByExactContentBeforeOptionNumber(t *testing.T) {
	items := []wire.Practice{{ID: "p"}}
	one := spanCandidate{Line: 0, Usage: wire.Usage{Surface: "Could", Meaning: "할 수 있을까요", Sense: "modal"}}
	two := spanCandidate{Line: 1, Usage: wire.Usage{Surface: "separately", Meaning: "따로", Sense: "apart"}}
	s := suggestions{"p": {one, two}}
	s.confirm(items, `[{"index":0,"keep":[{"option":0,"line":0,"surface":"Could","meaning":"따로"},{"option":0,"line":1,"surface":"separately","meaning":"따로"}]}]`)
	if !slices.Equal(s["p"], []spanCandidate{two}) {
		t.Fatal(s)
	}
	other := two
	other.Usage.Sense = "another"
	s["p"] = []spanCandidate{one, two, other}
	s.confirm(items, `[{"index":0,"keep":[{"option":0,"line":1,"surface":"separately","meaning":"따로"}]}]`)
	if len(s["p"]) != 0 {
		t.Fatal("ambiguous sense selected without matching index")
	}
}
