package generator

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func editorialCategory(t *testing.T, prompt string) string {
	t.Helper()
	_, raw, ok := strings.Cut(prompt, "Production data: ")
	var request struct {
		Assignment writerAssignment `json:"assignment"`
	}
	if !ok || json.Unmarshal([]byte(raw), &request) != nil || request.Assignment.Category == "" {
		t.Fatal("expected a writing assignment")
	}
	return request.Assignment.Category
}

func reviewedPractice(t *testing.T, db *sql.DB) wire.Practice {
	t.Helper()
	var raw string
	if err := db.QueryRow("SELECT payload FROM outbox").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var p wire.Practice
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if p.Study == nil {
		t.Fatal("published practice missing study material")
	}
	return p
}

// Exercise the actual outbox boundary, including a writer error that the
// editor can resolve without sending the dialogue back to the writer.
func TestEditorMustResolveAllDefects(t *testing.T) {
	for _, tc := range []struct {
		name            string
		invalidOriginal bool
		response        string
		publish         bool
	}{
		{"repair title", true, `{"decision":"correct","reason":"제목 번역","changes":{"title":"약속 잡기"}}`, true},
		{"approve broken title", true, approveLesson, false},
		{"definition for another word", false, `{"decision":"correct","reason":"verb","changes":{"lines":[{"line":1,"cards":[{"surface":"bank on","meaning":"의지하다","baseMeaning":"의지하다","gloss":"rail vehicle"}]}]}}`, false},
		{"rebind without base meaning", false, `{"decision":"correct","reason":"verb","changes":{"lines":[{"line":1,"cards":[{"surface":"bank on","meaning":"의지하다","gloss":"rely on"}]}]}}`, false},
		{"invented sense", false, `{"decision":"correct","reason":"verb","changes":{"lines":[{"line":1,"cards":[{"surface":"bank on","meaning":"믿다","sense":"invented"}]}]}}`, false},
		{"two edits at one range", false, `{"decision":"correct","reason":"verb","changes":{"lines":[{"line":1,"cards":[{"surface":"bank on","meaning":"믿다"},{"surface":"bank on","start":6,"meaning":"기대다"}]}]}}`, false},
		{"unquoted phrase", false, `{"decision":"correct","reason":"object","changes":{"lines":[{"line":1,"cards":[{"surface":"bank on her","meaning":"그녀를 믿다"}]}]}}`, false},
		{"wrong assignment", false, `{"decision":"correct","reason":"category","changes":{"category":"other"}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, lex := dailyTestDB(t)
			calls := 0
			s := Publisher{DailyCalls: 3, Request: func(_ context.Context, prompt string) (string, error) {
				calls++
				switch calls {
				case 1:
					raw := writeLesson(t, prompt, 1)
					if tc.invalidOriginal {
						raw = strings.Replace(raw, "도움 요청 1", "English title", 1)
					}
					return raw, nil
				case 2, 3:
					_, data, ok := strings.Cut(prompt, "Review data: ")
					var input struct {
						Draft  lesson.Draft `json:"draft"`
						Errors string       `json:"validationErrors"`
					}
					if !ok || json.Unmarshal([]byte(data), &input) != nil || input.Draft.Title == "" || (input.Errors != "") != tc.invalidOriginal {
						t.Fatalf("incorrect editorial context %s", data)
					}
					return tc.response, nil
				default:
					t.Fatal("unexpected call", calls)
					return "", nil
				}
			}}
			if err := s.Daily(t.Context(), db, lex, "en"); !errors.Is(err, publication.ErrDailyCalls) {
				t.Fatal(err)
			}
			if (tc.publish && calls != 2) || (!tc.publish && calls != 3) {
				t.Fatal("only failed corrections should retry review once", calls)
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
			draft := historyDialogue("ja", editorialCategory(t, prompt), 1)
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
		switch calls {
		case 2:
			return `{"decision":"correct","reason":"제목과 독음","changes":{"title":"약속 시간 확인","lines":[{"line":1,"annotated":"[間|ま]に合う？"}]}}`, nil
		case 3:
			if !strings.Contains(input.Failed, "annotated") || input.Draft.Lines[0].Annotated != "[間|ま]に[合|あ]う？" {
				t.Fatal("discarded edit leaked into draft or diagnostic is missing", data)
			}
			return `{"decision":"correct","reason":"제목 번역","changes":{"title":"약속 시간 확인"}}`, nil
		default:
			t.Fatal("unexpected generation")
			return "", nil
		}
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
	p := reviewedPractice(t, db)
	if p.Title != "약속 시간 확인" ||
		p.Lines[0].ReadingFor(p.Lines[0].Uses[0]) != "まにあう" {
		t.Fatal(p)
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
			draft := lesson.Draft{Category: editorialCategory(t, prompt), Title: "열차 지연", Situation: "출근길에 열차가 지연되고 있다.", Lines: []lesson.Line{
				{Mine: true, Text: "🚆 I take two trains. The trains are late.", Translation: "기차 두 대를 타는데 기차들이 늦네.",
					Uses:   []lesson.Use{{Surface: "trains", Lemma: "train", Sense: "train", Meaning: "훈련한다", Start: new(14)}},
					Chunks: []lesson.Chunk{{Surface: "take two trains", Meaning: "기차 두 대를 타다"}, {Surface: "The trains are late", Meaning: "기차들이 늦네"}}},
				{Text: "I'll wait.", Translation: "기다릴게.", Uses: []lesson.Use{}, Chunks: []lesson.Chunk{}},
			}}
			raw, err := json.Marshal(draft)
			return string(raw), err
		}
		_, data, ok := strings.Cut(prompt, "Review data: ")
		var input struct {
			Errors string                                                    `json:"validationErrors"`
			Pairs  []struct{ Word, WordAnswer, Phrase, PhraseAnswer string } `json:"meaningPairs"`
		}
		// Use the JSON names supplied to the editor.
		if !ok || json.Unmarshal([]byte(data), &input, json.MatchCaseInsensitiveNames(true)) != nil || len(input.Pairs) != 1 || !strings.Contains(input.Errors, "baseMeaning") {
			t.Fatal(data)
		}
		pair := input.Pairs[0]
		if pair.Word != "trains" || pair.WordAnswer != "훈련한다" || pair.Phrase != "take two trains" || pair.PhraseAnswer != "기차 두 대를 타다" {
			t.Fatal(pair)
		}
		return `{"decision":"correct","reason":"noun in context","changes":{"lines":[{"line":1,"cards":[{"surface":"trains","start":14,"meaning":"기차들","baseMeaning":"기차"}]}]}}`, nil
	}}
	if err := source.Daily(t.Context(), db, lex, "en"); !errors.Is(err, publication.ErrDailyCalls) || calls != 2 {
		t.Fatal(err, calls)
	}
	p := reviewedPractice(t, db)
	first := p.Lines[0]
	wantWords := []wire.Usage{{Start: 14, End: 20, Surface: "trains", Lemma: "train", Sense: "train", Meaning: "기차들", BaseMeaning: "기차"}}
	wantChunks := []wire.Usage{
		{Start: 5, End: 20, Surface: "take two trains", Lemma: "take two trains", Sense: wire.ChunkSense(p.ID, 0, 5, 20), Meaning: "기차 두 대를 타다"},
		{Start: 22, End: 41, Surface: "The trains are late", Lemma: "The trains are late", Sense: wire.ChunkSense(p.ID, 0, 22, 41), Meaning: "기차들이 늦네"},
	}
	if !slices.Equal(first.Uses, wantWords) || !slices.Equal(first.Chunks, wantChunks) || first.Translation != "기차 두 대를 타는데 기차들이 늦네." {
		t.Fatal(first)
	}
}

// The first "saw" has only a contextual answer. Binding it to the verb must
// replace that answer, preserving the other occurrence and the larger phrase.
func TestReviewBindsDictionaryWordAtOneOccurrence(t *testing.T) {
	db, lex := dailyTestDB(t)
	if _, err := lex.Exec(`INSERT INTO senses VALUES
		(11,'vision','en','see','perceive by sight',''),
		(12,'tool','en','saw','cutting tool','');
		INSERT INTO forms VALUES ('saw','',11,0);`); err != nil {
		t.Fatal(err)
	}
	calls := 0
	source := Publisher{DailyCalls: 2, Request: func(_ context.Context, prompt string) (string, error) {
		calls++
		if calls == 1 {
			draft := lesson.Draft{Category: editorialCategory(t, prompt), Title: "공구 찾기", Situation: "작업실에서 본 공구를 이야기한다.", Lines: []lesson.Line{
				{Mine: true, Text: "I saw a saw.", Translation: "톱을 봤어.",
					Uses:   []lesson.Use{{Surface: "saw", Start: new(8), Lemma: "saw", Sense: "tool", Meaning: "톱", BaseMeaning: "톱"}},
					Chunks: []lesson.Chunk{{Surface: "saw", Start: new(2), Meaning: "봤어"}, {Surface: "saw a saw", Meaning: "톱을 봤어"}}},
				{Text: "Where?", Translation: "어디서?", Uses: []lesson.Use{}, Chunks: []lesson.Chunk{}},
			}}
			raw, err := json.Marshal(draft)
			return string(raw), err
		}
		return `{"decision":"correct","reason":"link the past tense of see","changes":{"lines":[{"line":1,"cards":[{"surface":"saw","start":2,"meaning":"봤어","baseMeaning":"보다","gloss":"perceive by sight"}]}]}}`, nil
	}}
	if err := source.Daily(t.Context(), db, lex, "en"); !errors.Is(err, publication.ErrDailyCalls) || calls != 2 {
		t.Fatal(err, calls)
	}
	p := reviewedPractice(t, db)
	wantWords := []wire.Usage{
		{Start: 2, End: 5, Surface: "saw", Lemma: "see", Sense: "vision", Meaning: "봤어", BaseMeaning: "보다"},
		{Start: 8, End: 11, Surface: "saw", Lemma: "saw", Sense: "tool", Meaning: "톱", BaseMeaning: "톱"},
	}
	wantChunks := []wire.Usage{{Start: 2, End: 11, Surface: "saw a saw", Lemma: "saw a saw", Sense: wire.ChunkSense(p.ID, 0, 2, 11), Meaning: "톱을 봤어"}}
	if !slices.Equal(p.Lines[0].Uses, wantWords) || !slices.Equal(p.Lines[0].Chunks, wantChunks) {
		t.Fatal(p.Lines[0])
	}
}
