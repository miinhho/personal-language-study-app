package author

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/generator/plan"
	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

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
		instructions, body, ok := strings.Cut(prompt, lessonFormat)
		if !strings.Contains(instructions, lesson.LineInstructions(lang)) {
			t.Fatal("missing line instructions", lang)
		}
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
		for i, l := range c.Lines {
			var spans [][2]int
			var cards []wire.Usage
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
				cards = append(cards, wire.Usage{Start: lo, End: hi})
			}
			for _, chunk := range l.Chunks {
				check(chunk.Surface, chunk.Meaning, chunk.Start)
			}
			// Each speaker demonstrates multiple independent word lookups,
			// including a word that can also be saved as part of a phrase.
			phrases := spans
			spans = nil
			nested := false
			for _, u := range l.Uses {
				check(u.Surface, u.Meaning, u.Start)
				word := spans[len(spans)-1]
				for _, phrase := range phrases {
					if word == phrase {
						t.Fatal("duplicate word and phrase", u.Surface)
					}
					if phrase[0] <= word[0] && word[1] <= phrase[1] {
						nested = true
					}
				}
			}
			if len(l.Uses) < 2 || !nested {
				t.Fatal("missing independent word lookups inside phrases", l)
			}
			if l.Reading != "" || (lang == "ja") != (l.Annotated != "") {
				t.Fatal(lang, shape)
			}
			if lang == "ja" {
				want := []string{"かえりにえきまでむかえにきてくれない？", "いいよ。でるときにれんらくするね。"}
				line := wire.Line{Text: l.Text, Uses: cards}
				if err := lesson.Align(&line, l.Annotated); err != nil || line.Reading != want[i] {
					t.Fatal(l.Annotated, line.Reading, err)
				}
			}
		}
	}
}
