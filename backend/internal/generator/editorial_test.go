package generator

import (
	"context"
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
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

// The editor receives the word and the phrase from the same occurrence,
// even when the same spelling appears twice after a supplementary rune.
func TestContextualCorrectionReachesSavedCard(t *testing.T) {
	db, lex := dailyTestDB(t)
	calls := 0
	source := Publisher{DailyCalls: 2, Request: func(_ context.Context, prompt string) (string, error) {
		calls++
		if calls == 1 {
			var draft lesson.Draft
			if err := json.Unmarshal([]byte(writeLesson(t, prompt, 1)), &draft); err != nil {
				t.Fatal(err)
			}
			line := &draft.Lines[0]
			line.Text = "🚆 I take two trains. The trains are late."
			line.Translation = "기차 두 대를 타는데 기차들이 늦네."
			line.Uses = []lesson.Use{{Surface: "trains", Lemma: "train", Sense: "train", Meaning: "훈련한다", Start: new(14)}}
			line.Chunks = []lesson.Chunk{{Surface: "take two trains", Meaning: "기차 두 대를 타다"}, {Surface: "The trains are late", Meaning: "기차들이 늦네"}}
			raw, err := json.Marshal(draft)
			return string(raw), err
		}
		_, data, ok := strings.Cut(prompt, "Review data: ")
		var input struct {
			Draft lesson.Draft                                              `json:"draft"`
			Pairs []struct{ Word, WordAnswer, Phrase, PhraseAnswer string } `json:"meaningPairs"`
		}
		// Use the JSON names supplied to the editor.
		if !ok || json.Unmarshal([]byte(data), &input, json.MatchCaseInsensitiveNames(true)) != nil || len(input.Pairs) != 1 {
			t.Fatal(data)
		}
		pair := input.Pairs[0]
		if pair.Word != "trains" || pair.WordAnswer != "훈련한다" || pair.Phrase != "take two trains" || pair.PhraseAnswer != "기차 두 대를 타다" {
			t.Fatal(pair)
		}
		input.Draft.Lines[0].Uses[0].Meaning = "기차들"
		raw, err := json.Marshal(map[string]any{"decision": "correct", "reason": "noun in context", "draft": input.Draft})
		return string(raw), err
	}}
	if err := source.Daily(t.Context(), db, lex, "en"); !errors.Is(err, publication.ErrDailyCalls) || calls != 2 {
		t.Fatal(err, calls)
	}
	var raw string
	if err := db.QueryRow("SELECT payload FROM outbox").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var p wire.Practice
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	first := p.Lines[0]
	if first.Uses[0].Meaning != "기차들" || first.Uses[0].Start != 14 || first.Chunks[0].Meaning != "기차 두 대를 타다" || first.Translation != "기차 두 대를 타는데 기차들이 늦네." {
		t.Fatal(first)
	}
}
