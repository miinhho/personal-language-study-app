package review

import (
	"context"
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func findingReport(t *testing.T, f cardFinding) string {
	t.Helper()
	f.Line = new(0)
	f.Reason = "정확한 표현으로 수정"
	raw, err := json.Marshal([]cardFinding{f})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Replace(approveLesson, `"cards":[]`, `"cards":`+string(raw), 1)
}

func TestCardFindingsUseExactUTF16Occurrence(t *testing.T) {
	lex := lessontest.Lexicon(t)
	p := wire.Practice{Lang: "ja", Lines: []wire.Line{{Mine: true, Text: "🚆いま、いま。", Chunks: []wire.Usage{{Start: 2, End: 4, Surface: "いま", Meaning: "지금"}}}, {}}}
	for _, tc := range []struct {
		field string
		start *int
		valid bool
	}{
		{"meaning", nil, false}, {"meaning", new(1), false}, {"meaning", new(2), true}, {"meaning", new(5), false},
		{"missing", nil, false}, {"missing", new(2), false}, {"missing", new(4), false}, {"missing", new(5), true},
	} {
		raw := findingReport(t, cardFinding{Surface: "いま", Start: tc.start, Field: tc.field, Replacement: "바로 지금"})
		v, err := Parse(t.Context(), lex, p, raw)
		var invalid *InvalidReport
		if tc.valid {
			if err != nil || v.Decision != Revise || !strings.Contains(v.Feedback, "UTF-16 start ") {
				t.Fatalf("%s: %+v %v", raw, v, err)
			}
		} else if !errors.As(err, &invalid) {
			t.Fatalf("%s: %+v %v", raw, v, err)
		}
	}
	// The same words may be reviewable twice. A change to the first meaning
	// should not be compared against the second one.
	p.Lines[0].Chunks = append(p.Lines[0].Chunks, wire.Usage{Start: 5, End: 7, Surface: "いま", Meaning: "바로 지금"})
	f := cardFinding{Surface: "いま", Start: new(2), Field: "meaning", Replacement: "바로 지금"}
	if _, err := Parse(t.Context(), lex, p, findingReport(t, f)); err != nil {
		t.Fatal(err)
	}
	f.Start = new(5)
	if _, err := Parse(t.Context(), lex, p, findingReport(t, f)); err == nil {
		t.Fatal("unchanged gloss at second position")
	}
}

func TestSenseCorrectionsRequireExactDictionaryEvidence(t *testing.T) {
	lex := lessontest.Lexicon(t)
	_, err := lex.Exec(`INSERT INTO senses VALUES
('vehicle','en','train','passenger train',''),('no-form','en','train','train as a verb',''),
('other-language','ja','train','train',''),('empty','en','train',' ','');
INSERT INTO forms VALUES ('trains','','vehicle',0),('trains','','other-language',0),('trains','','empty',0);`)
	if err != nil {
		t.Fatal(err)
	}
	p := wire.Practice{Lang: "en", Lines: []wire.Line{{Mine: true, Text: "trains and trains", Uses: []wire.Usage{{Start: 0, End: 6, Surface: "trains", Lemma: "train", Sense: "train"}}, Chunks: []wire.Usage{{Start: 11, End: 17, Surface: "trains"}}}, {}}}
	f := cardFinding{Start: new(0), Surface: "trains", Field: "sense", Replacement: "vehicle"}
	v, err := Parse(t.Context(), lex, p, findingReport(t, f))
	if err != nil || v.Decision != Revise || !strings.Contains(v.Feedback, "UTF-16 start 0") {
		t.Fatal(v, err)
	}
	for _, tc := range []struct {
		start       int
		replacement string
	}{
		{0, "unknown"}, {0, " "}, {0, "chunk:x"}, {0, "bank"}, {0, "train"}, {0, "no-form"}, {0, "other-language"}, {0, "empty"}, {11, "vehicle"},
	} {
		f.Start = &tc.start
		f.Replacement = tc.replacement
		var invalid *InvalidReport
		v, err := Parse(t.Context(), lex, p, findingReport(t, f))
		if tc.start == 11 || tc.replacement == "train" {
			if !errors.As(err, &invalid) {
				t.Fatalf("accepted ungrounded objection: %+v %v", tc, err)
			}
			continue
		}
		if err != nil || v.Decision != Revise || len(v.Review.Cards) != 1 || v.Review.Cards[0].Replacement != "" || len(v.Changes(p)) != 0 {
			t.Fatalf("lost finding or retained invalid sense: %+v %+v %v", tc, v, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	f.Start, f.Replacement = new(0), "vehicle"
	var invalid *InvalidReport
	mixed := strings.Replace(findingReport(t, f), `"setup":""`, `"setup":"fix premise"`, 1)
	mixed = strings.Replace(mixed, `"cards":[`, `"cards":[{},`, 1)
	if _, err := Parse(ctx, lex, p, mixed); !errors.Is(err, context.Canceled) || errors.As(err, &invalid) {
		t.Fatal(err)
	}
}

func TestMixedReviewKeepsOnlyVerifiedFindings(t *testing.T) {
	p := wire.Practice{Lang: "en", Lines: []wire.Line{{Mine: true, Text: "Keep it", Chunks: []wire.Usage{{Start: 0, End: 7, Surface: "Keep it", Meaning: "갖다"}}}, {}}}
	// The reviewer quoted a Korean gloss instead of the English surface.
	const ungrounded = `{"line":0,"surface":"갖다","field":"meaning","replacement":"가지다","reason":"wrong target"}`
	const valid = `{"line":0,"surface":"Keep it","field":"meaning","replacement":"가져","reason":"imperative"}`
	for _, bad := range []string{ungrounded, `{"line":"wrong type"}`, `{"injected":true}`} {
		raw := strings.Replace(approveLesson, `"cards":[]`, `"cards":[`+bad+`,`+valid+`]`, 1)
		v, err := Parse(t.Context(), nil, p, raw)
		if err != nil || v.Decision != Revise || v.DiscardedCards != 1 || len(v.Review.Cards) != 1 || !strings.Contains(v.Feedback, "imperative") || strings.Contains(v.Feedback, "wrong target") {
			t.Fatal(v, err)
		}
		if _, ok := v.LocalEdit(p); ok {
			t.Fatal("mixed report applied without editor")
		}
		raw = strings.Replace(raw, ","+valid, "", 1)
		var invalid *InvalidReport
		if _, err := Parse(t.Context(), nil, p, raw); !errors.As(err, &invalid) {
			t.Fatal("invalid-only report", err)
		}
		for field, want := range map[string]Decision{"setup": Revise, "dialogue": Revise, "categoryConflict": Reject} {
			mixed := strings.Replace(raw, `"`+field+`":""`, `"`+field+`":"fix setup"`, 1)
			v, err := Parse(t.Context(), nil, p, mixed)
			if err != nil || v.Decision != want || v.Feedback != "fix setup" || len(v.Review.Cards) != 0 {
				t.Fatal(v, err)
			}
		}
	}
}

func TestBoundaryObjectionWithoutSafeSpanRequiresEditor(t *testing.T) {
	p := wire.Practice{Lang: "en", Lines: []wire.Line{{Mine: true, Text: "Keep it", Chunks: []wire.Usage{{Start: 0, End: 7, Surface: "Keep it", Meaning: "가져"}}}, {}}}
	for _, suggestion := range []string{"", "Keep this"} {
		raw := findingReport(t, cardFinding{Field: "boundary", Surface: "Keep it", Replacement: suggestion})
		v, err := Parse(t.Context(), nil, p, raw)
		if err != nil || v.Decision != Revise || !strings.Contains(v.Feedback, "정확한 표현으로 수정") || strings.Contains(v.Feedback, "->") || strings.Contains(v.Feedback, "Keep this") {
			t.Fatal(v, err)
		}
		if _, ok := v.LocalEdit(p); ok {
			t.Fatal("applied an unverified edit")
		}
	}
}
