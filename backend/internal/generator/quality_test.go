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
	blind, err := reviewPrompt(t.Context(), lex, []wire.Practice{p}, true, "첫차 예매")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(blind, "otherSenses") || strings.Contains(blind, "teach skills") || strings.Contains(blind, "기차 기다리기") || strings.Contains(blind, "첫차 예매") ||
		!strings.Contains(blind, "railway cars") || !strings.Contains(blind, clauseCheck) ||
		!strings.Contains(prompt, clauseCheck) {
		t.Fatalf("blind review must preserve translation rules and dictionary evidence without scene framing: %s", blind)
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
			Uses: []wire.Usage{{Sense: "private-sense", Lemma: "変える"}}}, {Text: "いいよ。"}, {Mine: true, Text: "ありがとう。"}},
	}}
	prompt, err := EditorialPrompt(practices, []string{"친구와 수업을 조정한다"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"index":0`, `"lang":"ja"`, `"turns":[{"speaker":"learner","text":"時間を変えよう。"},{"speaker":"partner","text":"いいよ。"},{"speaker":"learner","text":"ありがとう。"}]`,
		`"recentSituations":["친구와 수업을 조정한다"]`,
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("missing %q in editorial prompt", want)
		}
	}
	for _, unwanted := range []string{"private-id", "private-sense", `"reading"`, `"translation"`, "じかんをかえよう。", "시간을 바꾸자.", `"uses"`, `"title"`, `"category"`, `"situation"`, `"tags"`, "수업 시간 변경", "친구와 수업 시간을 조정한다"} {
		if strings.Contains(prompt, unwanted) {
			t.Errorf("unexpected %q in editorial prompt", unwanted)
		}
	}
}

func TestEditorDoesNotSeePlannedOutcome(t *testing.T) {
	prompt, err := editorialPrompt([]wire.Practice{{ID: "p"}}, nil, map[string]sceneBrief{"p": {Category: categories[0], Goal: "private goal", Progression: []string{"private outcome"}}}, false)
	if err != nil || strings.Contains(prompt, "private goal") || strings.Contains(prompt, "private outcome") || !strings.Contains(prompt, `"assignedCategory":"`+categories[0]+`"`) {
		t.Fatal(prompt, err)
	}
}

func TestEditorialPromptIndexesAndEmptyInput(t *testing.T) {
	prompt, err := EditorialPrompt([]wire.Practice{{Title: "첫째"}, {Title: "둘째"}}, nil)
	if err != nil || !strings.Contains(prompt, `"index":1,"lang":""`) {
		t.Fatalf("missing second draft: %v %s", err, prompt)
	}
	prompt, err = EditorialPrompt(nil, nil)
	if err != nil || !strings.HasSuffix(prompt, `{"drafts":[]}`) {
		t.Fatalf("unexpected empty input: %v %s", err, prompt)
	}
}

func TestApplyEditorial(t *testing.T) {
	p := wire.Practice{
		ID: "practice1", CreatedAt: 1, Lang: "en", Title: "기존 제목", Category: "일상", Situation: "기존 상황",
		Lines: []wire.Line{
			{Mine: true, Text: "Wait.", Translation: "기다려.", Uses: []wire.Usage{{Start: 0, End: 4, Surface: "Wait", Lemma: "wait", Sense: "wait1", Meaning: "기다리다"}}},
			{Mine: false, Text: "Okay.", Translation: "알았어.", Uses: []wire.Usage{}},
		},
	}
	drafts := []wire.Practice{p, p}
	accepted := `{"index":0,"accepted":true,"reason":"","title":"잠깐 기다리기","situation":"친구에게 잠시 기다려 달라고 한다","category":"일상","tags":["기다림"]}`
	rejected := `{"index":1,"accepted":false,"reason":"응답의 역할이 맞지 않습니다."}`
	// A diagnostic in the original language still rejects the draft and is never published.
	if _, reasons, err := ApplyEditorial("["+accepted+`,{"index":1,"accepted":false,"reason":"役割が逆です。"}]`, drafts); err != nil || reasons[0] != "" || reasons[1] == "" {
		t.Fatalf("non-Korean rejection discarded valid sibling: %v %v", reasons, err)
	}
	got, reasons, err := ApplyEditorial("["+rejected+","+accepted+"]", drafts)
	if err != nil || len(got) != 2 || reasons[0] != "" || reasons[1] == "" {
		t.Fatalf("unexpected result: %v %v %v", got, reasons, err)
	}
	if got[0].Title != "잠깐 기다리기" || got[0].Category != "일상" || len(got[0].Tags) != 1 ||
		got[0].ID != p.ID || got[0].CreatedAt != p.CreatedAt || got[0].Lines[0].Uses[0] != p.Lines[0].Uses[0] || drafts[0].Title != "기존 제목" || got[1].Title != p.Title {
		t.Fatalf("editor changed original content: %+v", got)
	}
	withoutTags := strings.Replace(accepted, `,"tags":["기다림"]`, "", 1)
	if _, _, err := ApplyEditorial("["+withoutTags+"]", drafts[:1]); err != nil {
		t.Fatalf("optional tags: %v", err)
	}
	// Well-formed decisions with unusable content are retryable per item.
	for _, invalid := range []string{
		"[" + strings.Replace(accepted, "잠깐 기다리기", "出발 준비", 1) + "]",
		"[" + strings.Replace(accepted, `"title":"잠깐 기다리기"`, `"title":"Waiting"`, 1) + "]",
		"[" + strings.Replace(accepted, `"category":"일상"`, `"category":"없는 분류"`, 1) + "]",
		"[" + strings.Replace(accepted, `"tags":["기다림"]`, `"tags":["하나","둘","셋","넷"]`, 1) + "]",
		"[" + strings.Replace(accepted, `"tags":["기다림"]`, `"tags":["하나","하나"]`, 1) + "]",
	} {
		mixed := strings.TrimSuffix(invalid, "]") + "," + strings.Replace(accepted, `"index":0`, `"index":1`, 1) + "]"
		edited, reasons, err := ApplyEditorial(mixed, drafts)
		if err != nil || reasons[0] == "" || reasons[1] != "" || edited[0].Title != p.Title || edited[1].Title != "잠깐 기다리기" {
			t.Fatalf("content rejection %s: %v %v", invalid, reasons, err)
		}
	}
	for _, invalid := range []string{
		`null`, `[]`, `[{"index":0,"accepted":true,"reason":""}]`,
		"[" + strings.Replace(accepted, `"title":"잠깐 기다리기"`, `"title":null`, 1) + "]",
		"[" + strings.Replace(accepted, `"tags":["기다림"]`, `"tags":null`, 1) + "]",
		"[" + strings.Replace(accepted, `"reason":""`, `"reason":"오류"`, 1) + "]",
		"[" + strings.Replace(accepted, `"index":0`, `"index":0,"index":0`, 1) + "]",
		"[" + strings.Replace(accepted, `"index":0`, `"index":0,"extra":1`, 1) + "]",
		`[{"index":0,"accepted":false,"reason":"오류","title":null}]`,
		`[{"index":0,"accepted":false,"reason":""}]`,
	} {
		if _, _, err := ApplyEditorial(invalid, drafts[:1]); err == nil {
			t.Errorf("accepted invalid editorial response %s", invalid)
		}
	}
	if _, _, err := ApplyEditorial("["+accepted+","+accepted+"]", drafts); err == nil {
		t.Fatal("accepted duplicate indexes")
	}
	broken := p
	broken.ID = ""
	if _, _, err := ApplyEditorial("["+accepted+"]", []wire.Practice{broken}); err == nil {
		t.Fatal("accepted invalid practice")
	}
}
