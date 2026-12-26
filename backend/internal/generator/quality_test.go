package generator

import (
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestReviewPromptUsesExactDictionaryEvidence(t *testing.T) {
	lex := lexicon(t)
	p := wire.Practice{
		Lang: "en", Title: "기차", Category: "이동", Situation: "기차 기다리기",
		Lines: []wire.Line{{Text: "train", Uses: []wire.Usage{{
			Start: 0, End: 5, Surface: "train", Lemma: "train", Sense: "rail", Meaning: "기차",
		}}}},
	}
	prompt, err := ReviewPrompt(t.Context(), lex, []wire.Practice{p}, "첫차 예매")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"dictionaryGloss":"railway cars"`, `"otherSenses":["teach skills"]`, `"partOfSpeech":"noun"`, `"previousSituations":["첫차 예매"]`, `"index":0`, "Japanese pronunciation"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("missing %q in %s", want, prompt)
		}
	}
	if strings.Contains(prompt, `"sense"`) || strings.Contains(prompt, `"rail"`) {
		t.Fatal("local sense ID leaked")
	}
	p.Lines[0].Uses[0].Sense = "teach"
	prompt, err = ReviewPrompt(t.Context(), lex, []wire.Practice{p})
	if err != nil || !strings.Contains(prompt, `"dictionaryGloss":"teach skills"`) {
		t.Fatalf("wrong sense evidence: %v %s", err, prompt)
	}
	p.Lines[0].Uses[0].Sense = "missing"
	if _, err := ReviewPrompt(t.Context(), lex, []wire.Practice{p}); err == nil {
		t.Fatal("accepted unknown sense")
	}
	p.Lines[0].Uses[0].Sense = "rail"
	p.Lines[0].Uses[0].Lemma = "tram"
	if _, err := ReviewPrompt(t.Context(), lex, []wire.Practice{p}); err == nil {
		t.Fatal("accepted mismatched lemma")
	}
}

func TestCheckReview(t *testing.T) {
	got, err := CheckReview(`[{"index":1,"accepted":false,"reason":"번역 오류"},{"index":0,"accepted":true,"reason":""}]`, 2)
	if err != nil || len(got) != 2 || got[0] != "" || got[1] != "번역 오류" {
		t.Fatalf("unexpected decisions: %v %v", got, err)
	}
	for _, raw := range []string{
		`null`, `{}`, `[]`, `[{"index":0,"reason":""}]`,
		`[{"index":0,"accepted":null,"reason":""}]`,
		`[{"index":0,"accepted":"true","reason":""}]`,
		`[{"index":"0","accepted":true,"reason":""}]`,
		`[{"index":0,"accepted":false,"reason":"  "}]`,
		`[{"index":0,"accepted":true}]`,
		`[{"index":0,"accepted":true,"reason":null}]`,
		`[{"index":0,"accepted":true,"reason":"incorrect meaning"}]`,
		`[{"index":0,"index":0,"accepted":true,"reason":""}]`,
		`[{"index":0,"accepted":true,"reason":"","extra":1}]`,
		`[{"index":1,"accepted":true,"reason":""}]`,
		`[{"index":-1,"accepted":true,"reason":""}]`,
		`[{"index":0,"accepted":true,"reason":""}]{}`,
	} {
		if _, err := CheckReview(raw, 1); err == nil {
			t.Errorf("accepted invalid report %s", raw)
		}
	}
	if _, err := CheckReview(`[{"index":0,"accepted":true,"reason":""},{"index":0,"accepted":true,"reason":""}]`, 2); err == nil {
		t.Fatal("accepted duplicate index")
	}
	if _, err := CheckReview(`[]`, -1); err == nil {
		t.Fatal("accepted negative count")
	}
}
