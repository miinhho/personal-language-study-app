package generator

import (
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
