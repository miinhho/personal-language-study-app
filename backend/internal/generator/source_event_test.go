package generator

import (
	"context"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestSourceEventRequiresDistinctReadingsAndSpokenEvidence(t *testing.T) {
	drafts := []wire.Practice{{Lang: "en", Lines: []wire.Line{
		{Text: "I didn't get in."},
		{Text: "I couldn't even apply before the deadline."},
	}}}
	event := sourceEvent{Response: "acknowledge", Line: new(0), Claim: "I missed the application window.", Alternative: "I applied but was not selected.", Support: new(1), Quote: "couldn't even apply"}
	check := func(e *sourceEvent) error {
		return checkSourceEvents(drafts, []string{""}, []sourceReading{{Event: e}})
	}
	if err := check(&event); err != nil {
		t.Fatal(err)
	}
	korean := event
	korean.Claim, korean.Alternative = "신청 기간을 놓쳤다.", "신청했지만 선정되지 않았다."
	if err := check(&korean); err != nil {
		t.Fatal("the evidence must quote original speech, but review notes can be Korean", err)
	}
	if err := check(nil); err == nil {
		t.Fatal("accepted an ungrounded reading")
	}
	for _, change := range []func(*sourceEvent){
		func(e *sourceEvent) { e.Response = "" },
		func(e *sourceEvent) { e.Response = "unknown" },
		func(e *sourceEvent) { e.Line = nil },
		func(e *sourceEvent) { e.Support = new(0) },
		func(e *sourceEvent) { e.Quote = "I was rejected." },
		func(e *sourceEvent) { e.Quote = "." },
		func(e *sourceEvent) { e.Claim = "1234" },
		func(e *sourceEvent) { e.Alternative = e.Claim },
	} {
		bad := event
		change(&bad)
		if err := check(&bad); err == nil {
			t.Fatal("accepted invalid contrast", bad)
		}
	}
	if err := checkSourceEvents(drafts, []string{"어떤 단계인지 알 수 없다."}, []sourceReading{{}}); err != nil {
		t.Fatal("rejected source should not be forced into an interpretation", err)
	}
}

func TestReleaseReceivesFullSourcePredicateAfterEditorReview(t *testing.T) {
	p, err := ParseDraft(t.Context(), lexicon(t), draft, "en")
	if err != nil {
		t.Fatal(err)
	}
	p.Lines[0].Text = "Our train! Platform 3."
	raw := batchEditorAccept(t, draft)
	run := StockSource{Request: func(_ context.Context, prompt string) (string, error) {
		if strings.Contains(prompt, "Editorial data: ") {
			if !strings.Contains(prompt, eventInstructions) || strings.Contains(prompt, p.Lines[0].Translation) {
				t.Fatal("editor must see only original speech")
			}
			return raw, nil
		}
		if !strings.Contains(prompt, `"source":"Our train! Platform 3."`) || !strings.Contains(prompt, `"quote":"Our train!"`) {
			t.Fatal("release did not receive the entire source line")
		}
		return releaseApproval(1), nil
	}}.session(nil, "en", "run")
	run.indexed = true
	items, _, _, err := run.readSource(t.Context(), []wire.Practice{p}, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := run.judge(t.Context(), items, nil); err != nil {
		t.Fatal(err)
	}
	items[0].ID = "unrelated"
	if _, err := run.judge(t.Context(), items, nil); err == nil {
		t.Fatal("used another dialogue's source evidence")
	}
}

func TestOnlyValidWriterAlternativesReachReview(t *testing.T) {
	p := wire.Practice{Lines: []wire.Line{{Translation: "untranslated"}, {Translation: "출발하자!"}}}
	src := sourceReading{Rendering: []string{"기차야!", "가자!"}}
	alternate := adoptReading(&p, src)
	if alternate.Rendering[0] != "" || alternate.Rendering[1] != "출발하자!" || p.Lines[0].Translation != "기차야!" {
		t.Fatal("invalid writer text leaked to review or replaced the independent reading")
	}
}

func TestExpectedReplyTracksTheSourceQuestionOnSubsetRelease(t *testing.T) {
	verify := wire.Practice{ID: "v", Lang: "ja", Lines: []wire.Line{{Text: "ここは入口ですか。"}}}
	identify := wire.Practice{ID: "i", Lang: "ja", Lines: []wire.Line{{Text: "入口はどこですか。"}}}
	run := StockSource{}.session(nil, "ja", "test")
	for _, tc := range []struct {
		p                        wire.Practice
		kind, claim, alternative string
	}{
		{verify, "verify", "이곳이 입구인지 확인한다.", "여러 곳 중 입구를 찾는다."},
		{identify, "identify", "입구의 위치를 묻는다.", "이곳이 입구인지 확인한다."},
	} {
		e := sourceEvent{Response: tc.kind, Line: new(int), Claim: tc.claim, Alternative: tc.alternative, Support: new(int), Quote: tc.p.Lines[0].Text}
		if err := checkSourceEvents([]wire.Practice{tc.p}, []string{""}, []sourceReading{{Event: &e}}); err != nil {
			t.Fatal(err)
		}
		run.events[tc.p.ID] = e
	}
	prompt, err := run.eventPrompt("release", []wire.Practice{identify})
	if err != nil || strings.Contains(prompt, verify.Lines[0].Text) || !strings.Contains(prompt, `"response":"identify"`) || !strings.Contains(prompt, `"index":0`) {
		t.Fatal("wrong question type on subset retry", prompt, err)
	}
}

func TestReleaseLanguageAndEvidenceLimitMatchValidation(t *testing.T) {
	prompt, err := ReleasePrompt(releaseFixtures(1))
	if err != nil || !strings.Contains(prompt, "Korean (Hangul)") || !strings.Contains(prompt, "240 characters") {
		t.Fatal("missing evidence contract", err)
	}
	if !releaseKorean(strings.Repeat("가", 240)) || releaseKorean(strings.Repeat("가", 241)) || releaseKorean("発話の根拠") {
		t.Fatal("release evidence length or language disagrees with contract")
	}
}
