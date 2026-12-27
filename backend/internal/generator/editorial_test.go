package generator

import (
	"context"
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
)

// Exercise the actual outbox boundary, including a writer error that the
// editor can resolve without sending the dialogue back to the writer.
func TestEditorMustResolveAllDefects(t *testing.T) {
	for _, tc := range []struct {
		name            string
		invalidOriginal bool
		change          func(*lesson.Draft)
		publish         bool
	}{
		{"repair title", true, func(d *lesson.Draft) { d.Title = "약속 잡기" }, true},
		{"approve broken title", true, nil, false},
		{"incorrect sense", false, func(d *lesson.Draft) { d.Lines[0].Uses[0].Sense = "invented" }, false},
		{"unquoted phrase", false, func(d *lesson.Draft) { d.Lines[0].Chunks[0].Surface = "bank on her" }, false},
		{"wrong assignment", false, func(d *lesson.Draft) { d.Category = "other" }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, lex := dailyTestDB(t)
			stop := errors.New("next assignment")
			calls := 0
			s := Publisher{Request: func(_ context.Context, prompt string) (string, error) {
				calls++
				switch calls {
				case 1:
					raw := writeLesson(t, prompt, 1)
					if tc.invalidOriginal {
						raw = strings.Replace(raw, "도움 요청 1", "English title", 1)
					}
					return raw, nil
				case 2, 3:
					if calls == 3 && tc.publish {
						return "", stop
					}
					_, data, ok := strings.Cut(prompt, "Review data: ")
					var input struct {
						Draft  lesson.Draft `json:"draft"`
						Errors string       `json:"validationErrors"`
					}
					if !ok || json.Unmarshal([]byte(data), &input) != nil || (input.Errors != "") != tc.invalidOriginal {
						t.Fatalf("incorrect editorial context %s", data)
					}
					if tc.change == nil {
						return approveLesson, nil
					}
					tc.change(&input.Draft)
					out, err := json.Marshal(map[string]any{"decision": "correct", "reason": "title or card", "draft": input.Draft})
					return string(out), err
				default:
					return "", stop
				}
			}}
			if err := s.Daily(t.Context(), db, lex, "en"); !errors.Is(err, stop) {
				t.Fatal(err)
			}
			if !tc.publish && calls != 4 {
				t.Fatal("failed correction should retry review only once", calls)
			}
			var count, delivered int
			if err := db.QueryRow("SELECT count(*),(SELECT count(*) FROM outbox) FROM practices").Scan(&count, &delivered); err != nil || count != delivered || count > 1 || (count == 1) != tc.publish {
				t.Fatal(count, delivered, err)
			}
		})
	}
}
