package generator

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestCorrectionAppliesOnlyRequestedFields(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	p, err := ParseDraft(ctx, lex, draft, "en")
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(p)
	prompt, err := correctionPrompt(p, "첫 줄 번역과 단어 뜻을 확인하세요.")
	if err != nil || !strings.Contains(prompt, "Correction data: ") || !strings.Contains(prompt, p.Lines[0].Text) {
		t.Fatalf("missing correction context: %v", err)
	}
	if _, err := correctionPrompt(p, " "); err == nil {
		t.Fatal("accepted empty reason")
	}
	got, err := applyCorrection(ctx, lex, p, `{"edits":[{"line":0,"field":"translation","value":"우리 기차가 왔어!"},{"line":0,"field":"meaning","use":0,"value":"철도 열차"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	var want wire.Practice
	if err := json.Unmarshal(before, &want); err != nil {
		t.Fatal(err)
	}
	want.Lines[0].Translation = "우리 기차가 왔어!"
	want.Lines[0].Uses[0].Meaning = "철도 열차"
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected changes: %+v", got)
	}
	after, _ := json.Marshal(p)
	if string(before) != string(after) {
		t.Fatal("input was mutated")
	}
}

func TestCorrectionRejectsInvalidPatchesAtomically(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	p, err := ParseDraft(ctx, lex, draft, "en")
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(p)
	for _, raw := range []string{
		`{}`, `{"edits":null}`, `{"edits":[]}`, `{"edits":[{"field":"translation","value":"새 번역"}]}`,
		`{"edits":[{"line":null,"field":"translation","value":"새 번역"}]}`,
		`{"edits":[{"line":9,"field":"translation","value":"새 번역"}]}`,
		`{"edits":[{"line":0,"field":"text","value":"새 문장"}]}`,
		`{"edits":[{"line":0,"field":"reading","value":"かな"}]}`,
		`{"edits":[{"line":0,"field":"translation","use":null,"value":"새 번역"}]}`,
		`{"edits":[{"line":0,"field":"meaning","value":"새 뜻"}]}`,
		`{"edits":[{"line":0,"field":"meaning","use":1,"value":"새 뜻"}]}`,
		`{"edits":[{"line":0,"field":"meaning","use":0,"value":"English"}]}`,
		`{"edits":[{"line":0,"field":"translation","value":"우리 기차야!"}]}`,
		`{"edits":[{"line":0,"field":"translation","value":"새 번역"},{"line":0,"field":"translation","value":"다른 번역"}]}`,
		`{"edits":[{"line":0,"field":"translation","value":"새 번역","text":"변경"}]}`,
		`{"edits":[{"line":0,"line":1,"field":"translation","value":"새 번역"}]}`,
		`{"edits":[{"line":0,"field":"translation","value":"새 번역\n다음 줄"}]}`,
		`{"edits":[{"line":0,"field":"translation","value":"새 번역"}]} {}`,
	} {
		if _, err := applyCorrection(ctx, lex, p, raw); err == nil {
			t.Errorf("accepted %s", raw)
		}
		after, _ := json.Marshal(p)
		if string(before) != string(after) {
			t.Fatal("failed correction mutated input")
		}
	}
	// A structurally valid practice can still reference an invalid dictionary sense.
	p.Lines[0].Uses[0].Sense = "missing"
	if _, err := applyCorrection(ctx, lex, p, `{"edits":[{"line":0,"field":"translation","value":"새 번역"}]}`); err == nil {
		t.Fatal("accepted an unverified sense")
	}
}

func TestCorrectionJapaneseReading(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	data, err := os.ReadFile("../../../contracts/practice-ja.json")
	if err != nil {
		t.Fatal(err)
	}
	p, err := Parse(ctx, lex, strings.NewReader(string(data)), "")
	if err != nil {
		t.Fatal(err)
	}
	got, err := applyCorrection(ctx, lex, p, `{"edits":[{"line":0,"field":"reading","value":"マニアウ？"}]}`)
	if err != nil || got.Lines[0].Reading != "マニアウ？" || p.Lines[0].Reading != "まにあう？" {
		t.Fatalf("reading correction: %+v, %v", got, err)
	}
	for _, raw := range []string{
		`{"edits":[{"line":0,"field":"reading","value":"間に合う？"}]}`,
		`{"edits":[{"line":0,"field":"reading","value":"まにあう\n？"}]}`,
	} {
		if _, err := applyCorrection(ctx, lex, p, raw); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestCorrectionPatchesRequireUniqueCompleteIndexes(t *testing.T) {
	patches, err := correctionPatches(`[{"index":1,"edits":[]},{"index":0,"edits":[{"line":0,"field":"translation","value":"새 번역"}]}]`, 2)
	if err != nil || !strings.Contains(patches[0], "새 번역") || patches[1] != `{"edits":[]}` {
		t.Fatal(patches, err)
	}
	for _, raw := range []string{
		`[{"index":0,"edits":[]},{"index":0,"edits":[]}]`,
		`[{"index":0,"edits":[]},{"index":2,"edits":[]}]`,
		`[{"index":0,"edits":[]},{"edits":[]}]`,
		`[{"index":0,"edits":[]},{"index":1}]`,
		`[{"index":0,"edits":[]},{"index":1,"edits":[],"extra":true}]`,
		`[{"index":0,"edits":[]}]`,
	} {
		if _, err := correctionPatches(raw, 2); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}
