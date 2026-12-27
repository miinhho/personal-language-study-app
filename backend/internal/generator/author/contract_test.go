package author

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/generator/plan"
	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
)

func TestProductionPromptOmitsPrivateHistory(t *testing.T) {
	a := plan.Assignment{Category: "교통", RecentSituations: []string{"표를 사는 중"}}
	a.Learner.Seen = map[string]bool{"private": true}
	initial, err := Write("en", a, "")
	if err != nil {
		t.Fatal(err)
	}
	_, raw, ok := strings.Cut(initial, "Production data: ")
	if !ok || strings.Contains(raw, "private") || strings.Contains(raw, `"prior"`) || strings.Contains(raw, `"feedback"`) {
		t.Fatal(raw)
	}
}

func TestOnlyNudgeRepeatedOpeningRoles(t *testing.T) {
	for mine, expected := range map[bool]string{true: "partner", false: "learner"} {
		a := plan.Assignment{RecentOpenings: []learner.OpeningTurn{{Mine: mine}, {Mine: mine}}}
		prompt, err := Write("en", a, "")
		if err != nil || !strings.Contains(prompt, `"preferredOpener":"`+expected+`"`) {
			t.Fatal(err, prompt)
		}
		a.RecentOpenings[1].Mine = !mine
		prompt, err = Write("en", a, "")
		if err != nil || strings.Contains(prompt, `"preferredOpener"`) {
			t.Fatal(err, prompt)
		}
	}
}

func TestProductionExampleMatchesLanguage(t *testing.T) {
	for _, lang := range []string{"en", "ja"} {
		prompt, err := Write(lang, plan.Assignment{Category: "업무"}, "")
		if err != nil {
			t.Fatal(err)
		}
		_, body, ok := strings.Cut(prompt, lessonFormat)
		shape, requestJSON, end := strings.Cut(body, productionData)
		var actual request
		if !end || json.Unmarshal([]byte(requestJSON), &actual) != nil || actual.Assignment.Category != "업무" || actual.Lang != lang {
			t.Fatal("example replaced the real assignment", requestJSON)
		}
		var c lesson.Draft
		if !ok || !end || json.Unmarshal([]byte(shape), &c) != nil || len(c.Lines) != 2 || c.Category != "교통" {
			t.Fatal(shape)
		}
		if c.Lines[0].Mine == c.Lines[1].Mine || len(c.Lines[0].Uses) == 0 {
			t.Fatal("missing example speaker or dictionary use", shape)
		}
		// Demonstrate distinct tap targets inside a single sentence.
		// Two separate sentences in the same turn would not demonstrate this.
		first := c.Lines[0]
		if len(first.Chunks) < 2 || strings.ContainsAny(strings.TrimRight(first.Text, ".?!。！？"), ".?!。！？") {
			t.Fatal("expected multiple selections inside the opening sentence", first)
		}
		for _, l := range c.Lines {
			if len(l.Chunks) == 0 {
				t.Fatal("missing partner or learner example", l)
			}
			var spans [][2]int
			check := func(surface, meaning string, start *int) {
				t.Helper()
				lo, hi, err := lesson.CardRange(lang, l.Text, surface, start)
				if err != nil || !lesson.Korean(meaning) || meaning == l.Translation {
					t.Fatalf("invalid card %q -> %q: %v", surface, meaning, err)
				}
				for _, other := range spans {
					if lo < other[1] && other[0] < hi {
						t.Fatalf("another example card would mask a tap on %q", surface)
					}
				}
				spans = append(spans, [2]int{lo, hi})
			}
			for _, chunk := range l.Chunks {
				check(chunk.Surface, chunk.Meaning, chunk.Start)
			}
			// A word and its surrounding expression can both be saved.
			spans = nil
			for _, u := range l.Uses {
				check(u.Surface, u.Meaning, u.Start)
			}
			if (lang == "ja") != (l.Reading != "") {
				t.Fatal(lang, shape)
			}
		}
	}
}
