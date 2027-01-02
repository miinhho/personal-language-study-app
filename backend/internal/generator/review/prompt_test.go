package review

import (
	"encoding/json/v2"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestReviewCardReadings(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "review.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lex := lessontest.Lexicon(t)
	draft := lesson.Draft{Title: "마감일", Category: "업무", Situation: "동료에게 마감일을 맞출 수 있는지 묻는다.", Lines: []lesson.Line{
		{Mine: true, Text: "1日までに間に合う？", Annotated: "[1日|ついたち]までに[間|ま]に[合|あ]う？", Translation: "1일까지 맞출 수 있어?",
			Uses:   []lesson.Use{{Surface: "間に合う", Lemma: "間に合う", Sense: "arrive", Meaning: "시간에 맞다", BaseMeaning: "시간에 맞다"}},
			Chunks: []lesson.Chunk{{Surface: "1日", Meaning: "1일"}, {Surface: "1日までに間に合う", Meaning: "1일까지 맞추다"}}},
		{Text: "1日あればね。", Annotated: "[1日|いちにち]あればね。", Translation: "하루만 있으면 돼.",
			Uses: []lesson.Use{}, Chunks: []lesson.Chunk{{Surface: "1日", Meaning: "하루"}}},
	}}
	p, err := draft.Practice(ctx, lex, "ja", "deadline", 1, draft.Category)
	if err != nil {
		t.Fatal(err)
	}
	prompt, err := Prompt(ctx, db, lex, "ja", draft.Category, draft, "", "", p.Lines)
	if err != nil {
		t.Fatal(err)
	}
	rules, raw, ok := strings.Cut(prompt, "Review data: ")
	var input struct {
		Readings []cardReading `json:"cardReadings"`
	}
	if !ok || !strings.Contains(rules, lesson.LineInstructions("ja")) || json.Unmarshal([]byte(raw), &input) != nil {
		t.Fatal(prompt)
	}
	want := []cardReading{
		{1, 5, "間に合う", "まにあう", "시간에 맞다"},
		{1, 0, "1日までに間に合う", "ついたちまでにまにあう", "1일까지 맞추다"},
		{1, 0, "1日", "ついたち", "1일"},
		{2, 0, "1日", "いちにち", "하루"},
	}
	if !slices.Equal(input.Readings, want) {
		t.Fatal(input.Readings)
	}
	draft.Lines[0].Annotated = "1日までに[間|ま]に[合|あ]う？"
	partial, issue := draft.Practice(ctx, lex, "ja", "deadline", 1, draft.Category)
	if issue == nil {
		t.Fatal("accepted missing annotation")
	}
	prompt, err = Prompt(ctx, db, lex, "ja", draft.Category, draft, issue.Error(), "", partial.Lines)
	_, raw, ok = strings.Cut(prompt, "Review data: ")
	if err != nil || !ok || json.Unmarshal([]byte(raw), &input) != nil || !slices.Equal(input.Readings, want[3:]) || !strings.Contains(prompt, "line 1.annotated") {
		t.Fatal("editor needs the defect and intact readings of the other turns", err, prompt)
	}
}

func TestLegacyReviewPreservesReading(t *testing.T) {
	p := wire.Practice{Lang: "ja", Lines: []wire.Line{{Text: "今日です。", Reading: "きょうです。", Chunks: []wire.Usage{{Surface: "今日", End: 2, Meaning: "오늘"}}}}}
	check := func(prompt string, err error) {
		t.Helper()
		rules, raw, ok := strings.Cut(prompt, "Review data: ")
		if err != nil || !ok || strings.Contains(rules, lesson.LineInstructions("ja")) || strings.Contains(raw, "cardReadings") || strings.Contains(raw, `"annotated"`) || !strings.Contains(raw, `"reading":"きょうです。"`) {
			t.Fatal(err, prompt)
		}
	}
	check(ImportPrompt(t.Context(), nil, p))
	check(EnrichPrompt(t.Context(), nil, p))
}
