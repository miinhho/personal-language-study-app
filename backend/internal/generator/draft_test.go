package generator

import (
	"errors"
	"strings"
	"testing"
)

func TestParseDraftOffsets(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	withoutOffsets := strings.Replace(draft, `"start":4,"end":9,`, "", 1)
	withEmoji := strings.Replace(withoutOffsets, "Our train!", "🚆 Our train!", 1)
	p, err := ParseDraft(ctx, lex, withEmoji, "en")
	if err != nil {
		t.Fatal(err)
	}
	if u := p.Lines[0].Uses[0]; u.Start != 7 || u.End != 12 {
		t.Fatalf("UTF-16 offsets = [%d,%d), want [7,12)", u.Start, u.End)
	}
	if _, err := Parse(ctx, lex, strings.NewReader(withoutOffsets), ""); err == nil {
		t.Fatal("offline imports must still require offsets")
	}
	repeated := strings.Replace(withoutOffsets, "Our train!", "Our train train!", 1)
	if _, err := ParseDraft(ctx, lex, repeated, "en"); err == nil {
		t.Fatal("ambiguous surface accepted without offsets")
	}
	explicit := strings.Replace(repeated, `"surface":"train"`, `"start":10,"end":15,"surface":"train"`, 1)
	p, err = ParseDraft(ctx, lex, explicit, "en")
	if err != nil {
		t.Fatal(err)
	}
	if u := p.Lines[0].Uses[0]; u.Start != 10 || u.End != 15 {
		t.Fatalf("explicit offsets changed: %+v", u)
	}
	for _, bad := range []string{
		strings.Replace(explicit, `"start":10,`, "", 1),
		strings.Replace(explicit, `"start":10`, `"start":null`, 1),
		strings.Replace(explicit, `"start":10`, `"start":0`, 1),
		strings.Replace(withoutOffsets, "Our train!", "Our bus!", 1),
	} {
		if _, err := ParseDraft(ctx, lex, bad, "en"); err == nil {
			t.Fatalf("accepted invalid offsets: %s", bad)
		}
	}
}

func TestParseDraftRejectsMalformedFields(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	for _, bad := range []string{
		strings.Replace(draft, `"mine":false,`, "", 1),
		strings.Replace(draft, `"mine":false`, `"mine":null`, 1),
		strings.Replace(draft, `"mine":false`, `"mine":true,"mine":false`, 1),
		strings.Replace(draft, `"lang":"en"`, `"Lang":"en"`, 1),
		strings.Replace(draft, `"sense":"rail"`, `"sense":"rail","extra":1`, 1),
		strings.Replace(draft, `"meaning":"기차"`, `"meaning":null`, 1),
		strings.Replace(draft, `"uses":[]`, `"uses":null`, 1),
	} {
		if _, err := ParseDraft(ctx, lex, bad, "en"); err == nil {
			t.Fatalf("accepted malformed draft: %s", bad)
		}
	}
}

func TestUniqueSurfaceRangeOverlapping(t *testing.T) {
	if _, _, err := uniqueSurfaceRange("aaaa", "aaa"); err == nil {
		t.Fatal("overlapping matches must be ambiguous")
	}
	if _, _, err := uniqueSurfaceRange("text", ""); err == nil {
		t.Fatal("empty surface must be rejected")
	}
}

func TestProvisionalTitleOnlyAllowedBeforeEditing(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	raw := strings.Replace(draft, "기차 여행", "Train ride", 1)
	if _, err := ParseDraft(ctx, lex, raw, "en"); err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(ctx, lex, strings.NewReader(raw), "en"); err == nil {
		t.Fatal("import bypassed Korean title check")
	}
}

func TestOnlyDraftsMayOmitUnusedExpressionLists(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	raw := strings.ReplaceAll(draft, `,"uses":[]`, "")
	got, err := ParseDraft(ctx, lex, raw, "en")
	if err != nil {
		t.Fatal(err)
	}
	if got.Lines[1].Uses == nil || len(got.Lines[1].Uses) != 0 || len(got.Lines[0].Uses) != 1 {
		t.Fatal("incorrectly normalized usage lists")
	}
	if _, err := Parse(ctx, lex, strings.NewReader(raw), "en"); err == nil {
		t.Fatal("accepted incomplete import")
	}
	noExpression := strings.Replace(raw, `,"uses":[{"start":4,"end":9,"surface":"train","lemma":"train","sense":"rail","meaning":"기차"}]`, "", 1)
	if _, err := ParseDraft(ctx, lex, noExpression, "en"); err == nil {
		t.Fatal("accepted empty dialogue annotations")
	}
}

func TestOnlyPlannedInferredCandidatesCanBeOmitted(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	const candidate = `{"surface":"bring it back","sense":"return","lemma":"bring back","meaning":"돌려주다"}`
	const primary = `{"surface":"train","lemma":"train","sense":"rail","meaning":"기차"}`
	raw := strings.Replace(draft, "Our train!", "🚆 I'll bring it back on the train.", 1)
	raw = strings.Replace(raw, `{"start":4,"end":9,`+primary[1:], candidate+","+primary, 1)
	p, err := parse(ctx, lex, strings.NewReader(raw), "en", plannedDialogue)
	if err != nil || p.Lines[0].Text != "🚆 I'll bring it back on the train." || len(p.Lines[0].Uses) != 1 {
		t.Fatal(p, err)
	}
	u := p.Lines[0].Uses[0]
	if u.Surface != "train" || u.Sense != "rail" || u.Start != 29 || u.End != 34 {
		t.Fatal(u)
	}
	for _, kind := range []inputKind{legacyDraft, importedPractice} {
		if _, err := parse(ctx, lex, strings.NewReader(raw), "en", kind); err == nil {
			t.Fatalf("optional filtering escaped to kind %d", kind)
		}
	}
	explicit := strings.Replace(raw, candidate, `{"start":8,"end":21,`+candidate[1:], 1)
	if _, err := parse(ctx, lex, strings.NewReader(explicit), "en", plannedDialogue); err == nil {
		t.Fatal("accepted explicit unresolved annotation")
	}
	only := strings.Replace(raw, ","+primary, "", 1)
	if _, err := parse(ctx, lex, strings.NewReader(only), "en", plannedDialogue); err == nil || !strings.Contains(err.Error(), "no registered form") {
		t.Fatal("lost the original diagnostic", err)
	}
	r := StockSource{Planned: true}.session(nil, "en", "test")
	r.indexed = true
	r.scenes = []sceneBrief{testSceneBrief("교통", "return")}
	for _, req := range []plan{{}, {Target: &reviewTarget{Sense: "return", Lemma: "bring back"}}} {
		ok, rejected, err := r.validateDrafts(ctx, lex, "en", req, 1, plannedLines(t, raw))
		if err != nil || len(ok) > 0 || rejected == nil || !strings.Contains(rejected.Error(), "return") {
			t.Fatal(ok, rejected, err)
		}
	}
	if err := lex.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := parse(ctx, lex, strings.NewReader(raw), "en", plannedDialogue); !errors.Is(err, errLexicon) {
		t.Fatal("dictionary error was hidden", err)
	}
}
