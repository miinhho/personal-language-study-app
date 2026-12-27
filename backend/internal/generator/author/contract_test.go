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
		prompt, err := Write(lang, plan.Assignment{Category: "교통"}, "")
		if err != nil {
			t.Fatal(err)
		}
		_, body, ok := strings.Cut(prompt, lessonFormat)
		shape, _, end := strings.Cut(body, productionData)
		var c lesson.Draft
		if !ok || !end || json.Unmarshal([]byte(shape), &c) != nil || len(c.Lines) != 2 || c.Category != "교통" {
			t.Fatal(shape)
		}
		if c.Lines[0].Mine == c.Lines[1].Mine || len(c.Lines[0].Uses) == 0 {
			t.Fatal("missing example speaker or dictionary use", shape)
		}
		for _, l := range c.Lines {
			if len(l.Chunks) == 0 || !strings.Contains(l.Text, l.Chunks[0].Surface) {
				t.Fatal("missing selectable phrase", shape)
			}
			for _, u := range l.Uses {
				if !strings.Contains(l.Text, u.Surface) || u.Surface == l.Chunks[0].Surface {
					t.Fatal("invalid or duplicate range", shape)
				}
			}
			if (lang == "ja") != (l.Reading != "") {
				t.Fatal(lang, shape)
			}
		}
	}
}
