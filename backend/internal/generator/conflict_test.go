package generator

import (
	"encoding/json/v2"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/generator/review"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestConflictSurvivesRestartAndTargetsOnlyTheSameOccurrence(t *testing.T) {
	p := wire.Practice{Lines: []wire.Line{{Mine: true, Text: "Go, go!", Chunks: []wire.Usage{{Start: 4, End: 6, Surface: "go", Meaning: "가"}}}, {Text: "Yes!"}}}
	report := func(replacement string) review.Verdict {
		t.Helper()
		raw := strings.Replace(approveLesson, `"cards":[]`, `"cards":[{"line":0,"surface":"go","field":"meaning","replacement":"`+replacement+`","reason":"교정"}]`, 1)
		v, err := review.Parse(t.Context(), nil, p, raw)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	var j job
	if j.recordReview(p, report("가자")) {
		t.Fatal("first request marked as reversal")
	}
	raw, err := j.encode()
	if err != nil {
		t.Fatal(err)
	}
	var restored job
	if err := json.Unmarshal([]byte(raw), &restored); err != nil {
		t.Fatal(err)
	}
	p.Lines[0].Chunks[0].Meaning = "가자"
	if !restored.recordReview(p, report("가")) || !strings.Contains(restored.Feedback, "Resolve the ambiguity") {
		t.Fatal(restored)
	}
	p.Lines[0].Text = "Go, go now!"
	if j.recordReview(p, report("가")) {
		t.Fatal("old dispute leaked into new context")
	}
}

func TestConflictDoesNotCrossSenseBoundary(t *testing.T) {
	change := review.CardChange{Line: 0, Start: 4, Text: "go, go", Surface: "go", Field: "sense", Before: "A", After: "B"}
	next := change
	next.Before, next.After = "B", "A"
	if !change.ReversedBy(next) {
		t.Fatal("undetected sense reversal")
	}
	next.Start = 0
	if change.ReversedBy(next) {
		t.Fatal("different occurrence")
	}
}
