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

func TestEditorialPromptContainsOnlySceneEvidence(t *testing.T) {
	practices := []wire.Practice{{
		ID: "private-id", Lang: "ja", Title: "수업 시간 변경", Category: "학교·학습",
		Situation: "친구와 수업 시간을 조정한다", Tags: []string{"수업"},
		Lines: []wire.Line{{Mine: true, Text: "時間を変えよう。", Reading: "じかんをかえよう。", Translation: "시간을 바꾸자.",
			Uses: []wire.Usage{{Sense: "private-sense", Lemma: "変える"}}}},
	}}
	prompt, err := EditorialPrompt(practices, []string{"친구와 수업을 조정한다"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"index":0`, `"lang":"ja"`, `"title":"수업 시간 변경"`, `"category":"학교·학습"`,
		`"situation":"친구와 수업 시간을 조정한다"`, `"mine":true`, `"text":"時間を変えよう。"`,
		`"reading":"じかんをかえよう。"`, `"translation":"시간을 바꾸자."`,
		`"recentSituations":["친구와 수업을 조정한다"]`,
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("missing %q in editorial prompt", want)
		}
	}
	for _, unwanted := range []string{"private-id", "private-sense", `"uses"`, `"accepted":true`} {
		if strings.Contains(prompt, unwanted) {
			t.Errorf("unexpected %q in editorial prompt", unwanted)
		}
	}
}

func TestEditorialPromptIndexesAndEmptyInput(t *testing.T) {
	prompt, err := EditorialPrompt([]wire.Practice{{Title: "첫째"}, {Title: "둘째"}}, nil)
	if err != nil || !strings.Contains(prompt, `"index":1,"lang":"","title":"둘째"`) {
		t.Fatalf("missing second draft: %v %s", err, prompt)
	}
	prompt, err = EditorialPrompt(nil, nil)
	if err != nil || !strings.HasSuffix(prompt, `{"drafts":[]}`) {
		t.Fatalf("unexpected empty input: %v %s", err, prompt)
	}
}
