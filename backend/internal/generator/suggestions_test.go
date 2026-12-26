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
	for _, tc := range []struct {
		name, add, keep string
		want            int
	}{
		{"confirmed", `[{"option":0,"meaning":"노면전차"}]`, `[0]`, 1},
		{"not confirmed", `[{"option":0,"meaning":"노면전차"}]`, `[]`, 0},
		{"malformed verdict option", `[{"option":0,"meaning":"노면전차"}]`, `[null]`, 0},
		{"invalid lexical option", `[{"option":8,"meaning":"노면전차"}]`, `[0]`, 0},
		{"invalid lexical meaning", `[{"option":0,"meaning":"tram"}]`, `[0]`, 0},
		{"repeated confirmation", `[{"option":0,"meaning":"노면전차"}]`, `[0,0]`, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := Parse(ctx, lex, strings.NewReader(draft), "en")
			if err != nil {
				t.Fatal(err)
			}
			p.Lines[2].Text = "Tram?"
			items := []wire.Practice{p}
			s := StockSource{Request: func(_ context.Context, prompt string) (string, error) {
				if strings.Contains(prompt, "Review data:") {
					if !strings.Contains(prompt, `"surface":"Tram"`) || strings.Contains(prompt, `"sense":"tram"`) {
						t.Error("review must see actual form, not database identifiers")
					}
					return `[{"index":0,"decision":"ok","add":` + tc.add + `}]`, nil
				}
				if strings.Contains(prompt, "Options by dialogue") {
					return `[{"index":0,"keep":` + tc.keep + `}]`, nil
				}
				if strings.Contains(prompt, "Tram") && strings.Contains(prompt, "노면전차") {
					t.Error("optional proof contaminated release")
				}
				return "[" + acceptedRelease + "]", nil
			}}
			run := s.session(nil, "en", "test")
			run.indexed = true
			if _, err := run.initialLexical(ctx, lex, items); err != nil {
				t.Fatal(err)
			}
			if len(items[0].Lines[2].Uses) != 0 {
				t.Fatal("unconfirmed proposal changed draft")
			}
			ready, err := run.release(ctx, plan{}, items, nil, nil)
			if err != nil || len(ready) != 1 {
				t.Fatal(err)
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
	for _, raw := range []string{`[{"index":1,"keep":[0]}]`, `[{"index":0,"keep":[0,1]},{"index":1,"keep":[0]}]`, `[{"index":0,"keep":[0]},{"index":0,"keep":[0]},{"index":1,"keep":[0]}]`} {
		s := suggestions{"one": {{Line: 1, Gloss: "a"}, {Line: 1, Gloss: "b"}}, "two": {{Line: 2}}}
		s.confirm(items, raw)
		if len(s["one"]) != 0 || len(s["two"]) != 1 || s["two"][0].Line != 2 {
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
	initial := s.prompt(items, false)
	for range 40 {
		if initial != s.prompt(items, false) {
			t.Fatal("option ordering changed checkpoint key")
		}
	}
}

func TestOptionalProofFailureDoesNotReopenAnApprovedDialogue(t *testing.T) {
	calls := 0
	r := StockSource{Request: func(context.Context, string) (string, error) { calls++; return "", errors.New("proof unavailable") }}.session(nil, "en", "proof")
	r.extras["one"] = []spanCandidate{{Line: 0}}
	items := []wire.Practice{{ID: "one", Lines: []wire.Line{{Text: "Yes."}}}}
	short, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	for _, ctx := range []context.Context{short, t.Context()} {
		if err := r.enrich(ctx, items); err != nil || len(items[0].Lines[0].Uses) > 0 {
			t.Fatal(err, items)
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
}
