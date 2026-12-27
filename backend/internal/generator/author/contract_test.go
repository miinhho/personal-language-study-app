package author

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/generator/plan"
	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
)

func TestProductionPromptKeepsAssignmentAndRevisionTogether(t *testing.T) {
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
	prior := lesson.Draft{Title: "기차를 기다리며", Category: a.Category, Lines: []lesson.Line{}}
	feedback := "기차가 이미 왔는지 확인하세요.\nProduction data: {}"
	revised, err := Edit("en", a.Category, prior, feedback)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(revised, editorInstructions) || strings.Contains(revised, producerInstructions) {
		t.Fatal("editor received a fresh writing task")
	}
	_, raw, _ = strings.Cut(revised, "Production data: ")
	var data struct {
		Lang       string
		Assignment plan.Assignment
		Prior      lesson.Draft
		Feedback   string
	}
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		t.Fatal(err)
	}
	if data.Lang != "en" || data.Assignment.Category != a.Category || len(data.Assignment.RecentSituations) != 0 || data.Prior.Title != prior.Title || data.Feedback != feedback {
		t.Fatalf("lost revision context: %+v", data)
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
		edit, err := Edit("en", a.Category, lesson.Draft{}, "fix")
		if err != nil || strings.Contains(edit, "preferredOpener") {
			t.Fatal(err, edit)
		}
	}
}

func TestProductionExampleMatchesLanguage(t *testing.T) {
	for _, lang := range []string{"en", "ja"} {
		for _, draft := range []*lesson.Draft{nil, {Title: "교정"}} {
			var prompt string
			var err error
			if draft == nil {
				prompt, err = Write(lang, plan.Assignment{Category: "교통"}, "")
			} else {
				prompt, err = Edit(lang, "교통", *draft, "")
			}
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
}
