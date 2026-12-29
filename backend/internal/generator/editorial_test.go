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

func TestOnlyApprovedJapaneseCheckpointCanPublishLegacyReadings(t *testing.T) {
	db, lex := dailyTestDB(t)
	draft := historyDialogue("ja", "일상", 1)
	draft.Lines = draft.Lines[:2]
	draft.Lines[0].Annotated, draft.Lines[0].Reading = "", "まにあう？"
	draft.Lines[1].Annotated, draft.Lines[1].Reading = "", "もちろん。"
	m := manuscript{db: db, lex: lex, lang: "ja", job: job{ID: "queued", CreatedAt: 1, Draft: &draft}}
	m.job.Assignment.Category = draft.Category
	if _, issue, err := m.validate(t.Context(), draft); err != nil || !strings.Contains(issue, "annotated") {
		t.Fatal("a new draft must supply ranges", issue, err)
	}
	m.job.Approved = true
	p, issue, err := m.validate(t.Context(), draft)
	if err != nil || issue != "" || p.Version() != 1 || p.Lines[0].Reading != "まにあう？" {
		t.Fatal("a reviewed checkpoint must retain its original reading", p, issue, err)
	}
}

func TestJapaneseReviewResumesWithOriginalAndFailedEdit(t *testing.T) {
	db, lex := dailyTestDB(t)
	calls := 0
	source := Publisher{Request: func(_ context.Context, prompt string) (string, error) {
		calls++
		if calls == 1 {
			var template lesson.Draft
			if err := json.Unmarshal([]byte(writeLesson(t, prompt, 1)), &template); err != nil {
				t.Fatal(err)
			}
			draft := historyDialogue("ja", template.Category, 1)
			draft.Title = "Meeting"
			raw, err := json.Marshal(draft)
			return string(raw), err
		}
		_, data, ok := strings.Cut(prompt, "Review data: ")
		var input struct {
			Draft  lesson.Draft `json:"draft"`
			Errors string       `json:"validationErrors"`
			Failed string       `json:"failedEditCheck"`
		}
		if !ok || json.Unmarshal([]byte(data), &input) != nil || input.Draft.Title != "Meeting" ||
			!strings.Contains(input.Errors, "title") || strings.Contains(input.Errors, "annotated") {
			t.Fatal("lost the original assignment or confused errors", data)
		}
		input.Draft.Title = "약속 시간 확인"
		switch calls {
		case 2:
			input.Draft.Lines[0].Annotated = "[間|ま]に合う？"
			input.Draft.Lines[1].Chunks = []lesson.Chunk{{Surface: "もちろん", Meaning: "물론이지"}}
			input.Draft.Lines[1].Uses = []lesson.Use{{Surface: "もちろん", Lemma: "もちろん", Sense: "unknown", Meaning: "물론"}}
		case 3:
			if !strings.Contains(input.Failed, "annotated") || !strings.Contains(input.Failed, "duplicates lines[1].uses[0]") {
				t.Fatal("discarded edit diagnostic missing", data)
			}
		default:
			t.Fatal("unexpected generation")
		}
		raw, err := json.Marshal(map[string]any{"decision": "correct", "reason": "title", "draft": input.Draft})
		return string(raw), err
	}}
	for _, step := range []struct{ limit, published int }{{2, 0}, {3, 1}} {
		source.DailyCalls = step.limit
		if err := source.Daily(t.Context(), db, lex, "ja"); !errors.Is(err, publication.ErrDailyCalls) || calls != step.limit {
			t.Fatal(err, calls)
		}
		var count int
		if err := db.QueryRow("SELECT count(*) FROM outbox").Scan(&count); err != nil || count != step.published {
			t.Fatal(err, count)
		}
	}
	var raw string
	if err := db.QueryRow("SELECT payload FROM outbox").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var p wire.Practice
	if err := json.Unmarshal([]byte(raw), &p); err != nil || p.Validate() != nil || p.Title != "약속 시간 확인" ||
		p.Lines[0].ReadingFor(p.Lines[0].Uses[0]) != "まにあう" {
		t.Fatal(err, raw)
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
