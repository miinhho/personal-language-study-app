package generator

import (
	"context"
	"strings"
	"testing"
)

func TestPlannedDraftSeparatesOptionalWriterAnnotations(t *testing.T) {
	lex := lexicon(t)
	// The second train annotation has a dictionary-valid but contextually
	// different sense. A third annotation has no surface in the line at all.
	raw := strings.Replace(draft, `"text":"Which platform?","translation":"몇 번 승강장이야?","mine":false,"uses":[]`,
		`"text":"Is this the train?","translation":"이게 기차야?","mine":false,"uses":[{"surface":"train","lemma":"train","sense":"teach","meaning":"훈련하다"},{"surface":"absent","lemma":"train","sense":"rail","meaning":"기차"}]`, 1)
	raw = strings.NewReplacer(`"mine":false`, `"mine":"swap"`, `"mine":true`, `"mine":false`).Replace(raw)
	raw = strings.ReplaceAll(raw, `"mine":"swap"`, `"mine":true`)
	s := StockSource{Request: func(context.Context, string) (string, error) { t.Fatal("unexpected model call"); return "", nil }}
	r := s.session(nil, "en", "test")
	r.indexed = true
	r.scenes = []sceneBrief{testSceneBrief("교통", "rail")}
	p := plan{assignedLabels: []string{"교통"}}
	drafts, rejected, err := r.validateDrafts(t.Context(), lex, "en", p, 1, plannedLines(t, raw))
	if err != nil || rejected != nil || len(drafts) != 1 {
		t.Fatalf("drafts=%d rejected=%v err=%v", len(drafts), rejected, err)
	}
	if got := focusSenses(drafts[0]); len(got) != 1 || got[0] != "rail" {
		t.Fatalf("focus=%v", got)
	}
	options := r.optional[drafts[0].ID]
	if len(options) != 1 || options[0].Usage.Sense != "teach" {
		t.Fatalf("options=%v", options)
	}

	// An invalid required annotation cannot be replaced by an unrelated option.
	r.scenes[0].Sense = "tram"
	drafts, rejected, err = r.validateDrafts(t.Context(), lex, "en", p, 1, plannedLines(t, raw))
	if err != nil || rejected == nil || len(drafts) != 0 {
		t.Fatalf("drafts=%d rejected=%v err=%v", len(drafts), rejected, err)
	}
}

func TestUnassignedFocusRequiresNovelVerifiedSense(t *testing.T) {
	lex := lexicon(t)
	r := (StockSource{}).session(nil, "en", "test")
	r.indexed = true
	r.scenes = []sceneBrief{testSceneBrief("교통", "")}
	p := plan{assignedLabels: []string{"교통"}, stockSenses: map[string]bool{"rail": true}}
	drafts, rejected, err := r.validateDrafts(t.Context(), lex, "en", p, 1, plannedLines(t, draft))
	if err != nil || rejected == nil || len(drafts) != 0 {
		t.Fatalf("drafts=%d rejected=%v err=%v", len(drafts), rejected, err)
	}
}
