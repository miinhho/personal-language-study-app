package generator

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func listenerFixture(t *testing.T, index int, meaning string) string {
	t.Helper()
	row := listenerReport{Index: &index}
	for i := range 4 {
		row.Turns = append(row.Turns, listenerTurn{Line: &i, Inference: meaning, Ambiguity: new(string)})
	}
	data, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestKoreanListenerSeesOnlyFinalSpeechAndRoles(t *testing.T) {
	p := wire.Practice{ID: "secret", Lang: "en", Title: "비밀제목", Category: "분류", Situation: "장면", Tags: []string{"태그"}, Lines: []wire.Line{
		{Text: "Secret utterance", Mine: true, Reading: "ひみつ", Translation: "고쳐 쓴 문장", Uses: []wire.Usage{{Meaning: "사전 의미"}}},
		{Text: "Another sentence", Mine: false, Translation: "마지막 대답"},
	}}
	run := StockSource{
		Listen: func(_ context.Context, prompt string) (string, error) {
			_, data, _ := strings.Cut(prompt, "Listener data: ")
			if data != `{"drafts":[{"index":0,"lines":[{"mine":true,"text":"고쳐 쓴 문장"},{"mine":false,"text":"마지막 대답"}]}]}` {
				t.Fatal("unexpected listener input", data)
			}
			return `[{"index":0,"turns":[{"line":0,"inference":"질문을 한다.","ambiguity":"주체가 여럿일 수 있다."},{"line":1,"inference":"상대가 대답한다.","ambiguity":""}]}]`, nil
		},
		Request: func(context.Context, string) (string, error) {
			t.Fatal("sent listener prompt to ordinary reviewer")
			return "", nil
		},
	}.session(nil, "en", "test")
	rows, err := run.listen(t.Context(), []wire.Practice{p})
	if err != nil || len(rows) != 1 || *rows[0].Turns[0].Ambiguity == "" {
		t.Fatal(rows, err)
	}
}

func TestListenerResumesMissingEvidenceAndReindexesReleaseSubset(t *testing.T) {
	ctx := t.Context()
	db := studyDB(t, filepath.Join(t.TempDir(), "study.sqlite"))
	if ok, err := database.ReserveGeneration(ctx, db, "en", "owner", 2); err != nil || !ok {
		t.Fatal(err)
	}
	const payload = `{"group":2}`
	if err := database.StageReview(ctx, db, "en", "owner", payload); err != nil {
		t.Fatal(err)
	}
	items := releaseFixtures(2)
	for i := range items {
		items[i].ID = []string{"first", "second"}[i]
		for j := range items[i].Lines {
			items[i].Lines[j].Translation = []string{"첫 대화", "다음 대화"}[i]
		}
	}
	listenerCalls, releaseCalls := 0, 0
	var budget []int
	exhausted := errors.New("budget exhausted")
	offline := errors.New("connection lost")
	src := StockSource{Planned: true, BeforeGroup: func(n int) error {
		budget = append(budget, n)
		if len(budget) == 2 {
			return exhausted
		}
		return nil
	}, Listen: func(_ context.Context, prompt string) (string, error) {
		listenerCalls++
		if listenerCalls == 1 {
			return "[" + listenerFixture(t, 0, "타는 곳을 묻는다.") + `,{"index":1,"turns":[]}]`, nil
		}
		if listenerCalls == 2 && (strings.Contains(prompt, "첫 대화") || !strings.Contains(prompt, "다음 대화")) {
			t.Fatal("repeated a valid listener row")
		}
		if listenerCalls == 3 {
			return "[" + listenerFixture(t, 0, "수정한 대사를 들었다.") + "," + listenerFixture(t, 1, "재확인했다.") + "]", nil
		}
		return "[" + listenerFixture(t, 0, "시간을 확인한다.") + "]", nil
	}, Request: func(_ context.Context, prompt string) (string, error) {
		releaseCalls++
		if releaseCalls == 1 {
			return "", offline
		}
		if !strings.Contains(prompt, "시간을 확인한다.") {
			t.Fatal("missing listener report")
		}
		if releaseCalls == 2 {
			if !strings.Contains(prompt, "타는 곳을 묻는다.") {
				t.Fatal("lost sibling evidence")
			}
			return releaseApproval(1), nil // second decision missing
		}
		if strings.Contains(prompt, "타는 곳을 묻는다.") || !strings.Contains(prompt, `"index":0,"turns"`) {
			t.Fatal("incorrect subset listener report")
		}
		return releaseApproval(1), nil
	}}
	run := src.session(db, "en", "run")
	run.owner, run.payload = "owner", payload
	for _, want := range []error{exhausted, offline, nil} {
		got, err := run.judge(ctx, items, nil)
		if !errors.Is(err, want) || err == nil && !slices.Equal(got, []string{"", ""}) {
			t.Fatal(got, err, want)
		}
	}
	if listenerCalls != 2 || releaseCalls != 3 || !slices.Equal(budget, []int{2, 2, 2, 1, 1}) {
		t.Fatal(listenerCalls, releaseCalls, budget)
	}
	items[0].Lines[0].Translation = "다른 대화"
	if _, err := run.listen(ctx, items); err != nil || listenerCalls != 3 {
		t.Fatal("reused evidence after final Korean changed", listenerCalls, err)
	}
}

func TestListenerCannotSubstituteVerdictsOrMalformedTurns(t *testing.T) {
	items := releaseFixtures(1)
	raw := "[" + listenerFixture(t, 0, "기차가 도착했다.") + "]"
	for _, bad := range []string{
		strings.Replace(raw, `"line":1`, `"line":0`, 1),
		strings.Replace(raw, `"ambiguity":""`, `"ambiguity":null`, 1),
		strings.Replace(raw, `"ambiguity":""`, `"ambiguity":"unknown"`, 1),
		strings.Replace(raw, `"turns":`, `"accepted":true,"turns":`, 1),
		strings.Replace(raw, "기차가 도착했다.", "", 1),
	} {
		calls := 0
		run := StockSource{Listen: func(context.Context, string) (string, error) { calls++; return bad, nil }, Request: func(context.Context, string) (string, error) {
			t.Fatal("release ran without sufficient listener evidence")
			return "", nil
		}}.session(nil, "en", "test")
		if _, err := run.judge(t.Context(), items, nil); err == nil || calls != 2 {
			t.Fatal(err, calls)
		}
	}
}
