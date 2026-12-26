package main

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

// This adapter follows the planned protocol and records actual stage calls.
// It deliberately fails one editorial request when requested.
type pipelineAdapter struct {
	plans, drafts, editors, lexical, listeners, releases atomic.Int32
	failEditor                                           atomic.Bool
}

func (a *pipelineAdapter) generate(_ context.Context, prompt string) (string, error) {
	switch {
	case strings.HasPrefix(prompt, "Build study cards"):
		return `[{"index":0,"translations":{"0":"가자"},"chunks":[],"add":[]}]`, nil
	case strings.Contains(prompt, "Options by dialogue"):
		return `[{"index":0,"keep":[{"option":0,"line":1,"surface":"Let's go","meaning":"가자"}]}]`, nil
	case strings.HasPrefix(prompt, "Plan "):
		a.plans.Add(1)
		return `[{"decision":{"condition":"운행 중","response":"Which platform?","outcome":"승강장을 확인한다","ifChanged":"운행이 끝나면 대체편을 찾는다"},"category":"교통","goal":"기차 승강장 확인","function":"정보 확인","grammarFocus":"Which ...?","setting":"역","learnerRole":"승객","partnerRole":"역 직원","stage":"탑승 전","register":"정중한 말투","difficulty":"초급","sense":""}]`, nil
	case strings.Contains(prompt, "Writing data: "):
		a.drafts.Add(1)
		return `[{"index":0,"lines":[{"text":"Our train!","translation":"우리 기차야!","mine":false,"uses":[{"surface":"train","lemma":"train","sense":"en:train","meaning":"기차"}]},{"text":"Let's go!","translation":"가자!","mine":true,"uses":[]},{"text":"Which platform?","translation":"몇 번 승강장이야?","mine":false,"uses":[]},{"text":"Three.","translation":"3번이야.","mine":true,"uses":[]}]}]`, nil
	case strings.Contains(prompt, "Editorial data: "):
		a.editors.Add(1)
		if a.failEditor.Swap(false) {
			return "", errors.New("simulated transport failure")
		}
		return `[{"index":0,"accepted":true,"reason":"","event":{"response":"identify","line":2,"claim":"A passenger asks where to board.","alternative":"A passenger asks when to board.","support":2,"quote":"Which platform?"},"title":"기차 승강장 확인","category":"교통","situation":"역에서 기차 승강장을 확인하는 상황","tags":[],"intent":"기차가 도착해서 승강장을 확인한다.","rendering":["기차 왔어!","가자!","몇 번 승강장이지?","삼 번이야."]}]`, nil
	case strings.Contains(prompt, "Review data: "):
		a.lexical.Add(1)
		return mockLexical(prompt)
	case strings.Contains(prompt, "Listener data: "):
		a.listeners.Add(1)
		return mockListener(prompt)
	case strings.Contains(prompt, "Release data: "):
		a.releases.Add(1)
		return mockRelease(prompt)
	default:
		return "", errors.New("unexpected pipeline prompt")
	}
}

// The listener receives Korean lines only. Bind its simulated inferences to
// those lines without consulting the original dialogue or its metadata.
func mockListener(prompt string) (string, error) {
	_, raw, ok := strings.Cut(prompt, "Listener data: ")
	if !ok {
		return "", errors.New("missing listener data")
	}
	var data struct {
		Drafts []struct {
			Index int `json:"index"`
			Lines []struct {
				Mine bool   `json:"mine"`
				Text string `json:"text"`
			} `json:"lines"`
		} `json:"drafts"`
	}
	if err := json.NewDecoder(strings.NewReader(raw)).Decode(&data); err != nil {
		return "", err
	}
	reports := make([]map[string]any, 0, len(data.Drafts))
	for _, draft := range data.Drafts {
		turns := make([]map[string]any, len(draft.Lines))
		for j, line := range draft.Lines {
			role := "상대방"
			if line.Mine {
				role = "학습자"
			}
			turns[j] = map[string]any{"line": j, "inference": role + "의 발화에서 전달되는 내용은 " + line.Text, "ambiguity": ""}
		}
		reports = append(reports, map[string]any{"index": draft.Index, "turns": turns})
	}
	dataBytes, err := json.Marshal(reports)
	return string(dataBytes), err
}

func TestMaintenanceBudgetResumesStagedDraftOnNextDay(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "study.sqlite")
	lexicon := soakLexicon(t)
	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if db != nil {
			db.Close()
		}
	}()
	a := &pipelineAdapter{}
	a.failEditor.Store(true)
	source := maintenanceSource(ctx, db, "en", 5, a.generate)
	err = maintenancePass(ctx, db, lexicon, "en", 1, 0, 1, source)
	if err == nil || !strings.Contains(err.Error(), "simulated transport failure") {
		t.Fatalf("expected interruption, got %v", err)
	}
	if pending, err := database.PendingReview(ctx, db, "en"); err != nil || pending == "" {
		t.Fatalf("draft not staged: %v", err)
	}
	if a.plans.Load() != 1 || a.drafts.Load() != 1 || a.editors.Load() != 1 || a.lexical.Load() != 0 {
		t.Fatal("planned review stages did not run")
	}
	if err := maintenancePass(ctx, db, lexicon, "en", 1, 0, 1, source); !errors.Is(err, errDailyCalls) {
		t.Fatalf("expected insufficient daily budget, got %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate the previous UTC day's budget without waiting for midnight.
	if _, err := db.ExecContext(ctx, "DELETE FROM daily_call_budget WHERE lang='en'"); err != nil {
		t.Fatal(err)
	}
	source = maintenanceSource(ctx, db, "en", 5, a.generate)
	if err := maintenancePass(ctx, db, lexicon, "en", 1, 0, 1, source); errors.Is(err, errDailyCalls) {
		if _, err := db.ExecContext(ctx, "DELETE FROM daily_call_budget WHERE lang='en'"); err != nil {
			t.Fatal(err)
		}
		if err := maintenancePass(ctx, db, lexicon, "en", 1, 0, 1, source); err != nil {
			t.Fatal(err)
		}
	} else if err != nil {
		t.Fatal(err)
	}
	if a.plans.Load() != 1 || a.drafts.Load() != 1 || a.editors.Load() != 2 || a.lexical.Load() != 1 || a.listeners.Load() != 1 || a.releases.Load() != 1 {
		t.Fatal("resume regenerated the draft or skipped review")
	}
	if n, err := database.Unread(ctx, db, "en"); err != nil || n != 1 {
		t.Fatalf("stock %d: %v", n, err)
	}
	if p, err := database.PendingReview(ctx, db, "en"); err != nil || p != "" {
		t.Fatalf("pending not cleared: %v", err)
	}
	if active, err := database.MaintenanceActive(ctx, db, "en"); err != nil || active {
		t.Fatalf("maintenance still active: %v", err)
	}
	if calls, err := database.DailyCalls(ctx, db, "en"); err != nil || calls < 1 || calls > 5 {
		t.Fatalf("new day calls %d: %v", calls, err)
	}
}

func TestFiveCallMaintenanceResumesListenerAndApproval(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "study.sqlite")
	lexicon := soakLexicon(t)
	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if db != nil {
			db.Close()
		}
	}()
	a := &pipelineAdapter{}
	source := maintenanceSource(ctx, db, "en", 5, a.generate)
	if err := maintenancePass(ctx, db, lexicon, "en", 1, 0, 1, source); !errors.Is(err, errDailyCalls) {
		t.Fatalf("first day: %v", err)
	}
	if calls, err := database.DailyCalls(ctx, db, "en"); err != nil || calls != 4 {
		t.Fatalf("first day calls %d: %v", calls, err)
	}
	if a.listeners.Load() != 0 || a.releases.Load() != 0 {
		t.Fatal("listener and release should wait for the next budget window")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "DELETE FROM daily_call_budget WHERE lang='en'"); err != nil {
		t.Fatal(err)
	}
	source = maintenanceSource(ctx, db, "en", 5, a.generate)
	if err := maintenancePass(ctx, db, lexicon, "en", 1, 0, 1, source); err != nil {
		t.Fatalf("second day: %v", err)
	}
	if a.plans.Load() != 1 || a.drafts.Load() != 1 || a.editors.Load() != 1 || a.lexical.Load() != 1 || a.listeners.Load() != 1 || a.releases.Load() != 1 {
		t.Fatal("resume repeated a completed stage")
	}
	if stock, err := database.Unread(ctx, db, "en"); err != nil || stock != 1 {
		t.Fatalf("stock %d: %v", stock, err)
	}
}

func TestTargetUsesPlannedPipelineWithoutDailyBudget(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lex, err := database.OpenLexicon(ctx, soakLexicon(t))
	if err != nil {
		t.Fatal(err)
	}
	defer lex.Close()
	a := &pipelineAdapter{}
	if err := targetStock(ctx, db, lex, "en", 1, 1, a.generate); err != nil {
		t.Fatal(err)
	}
	if a.plans.Load() != 1 || a.drafts.Load() != 1 || a.editors.Load() != 1 || a.lexical.Load() != 1 || a.releases.Load() != 1 {
		t.Fatal("target did not run the planned pipeline")
	}
	if n, err := database.DailyCalls(ctx, db, "en"); err != nil || n != 0 {
		t.Fatalf("target charged budget %d: %v", n, err)
	}
}

func mockRelease(prompt string) (string, error) {
	_, raw, ok := strings.Cut(prompt, "Release data: ")
	if !ok {
		return "", errors.New("missing release data")
	}
	var drafts []struct {
		Lines []json.RawMessage `json:"lines"`
	}
	if err := json.Unmarshal([]byte(raw), &drafts); err != nil {
		return "", err
	}
	check := map[string]any{"ok": true, "evidence": "질문과 응답이 일치합니다."}
	reports := make([]map[string]any, len(drafts))
	for i, d := range drafts {
		turns := make([]map[string]any, len(d.Lines))
		for j := range turns {
			turns[j] = map[string]any{"line": j, "effect": "advance", "prior": "none", "evidence": "대화가 이어집니다."}
		}
		reports[i] = map[string]any{"index": i, "accepted": true, "reason": "", "turns": turns, "checks": map[string]any{
			"roles": check, "naturalness": check, "translation": check, "metadata": check}}
	}
	data, err := json.Marshal(reports)
	return string(data), err
}

func mockLexical(prompt string) (string, error) {
	_, raw, _ := strings.Cut(prompt, "Review data: ")
	var data struct {
		Drafts []struct {
			Lines []struct {
				Translation string
				Uses        []json.RawMessage
			}
		}
	}
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return "", err
	}
	var reports []any
	for i, d := range data.Drafts {
		var turns []any
		var senses []string
		for _, l := range d.Lines {
			turns = append(turns, map[string]any{"quote": l.Translation, "inference": "승강장 정보를 확인합니다.", "match": true})
			for range l.Uses {
				senses = append(senses, "대화의 의미와 일치합니다.")
			}
		}
		reports = append(reports, map[string]any{"index": i, "decision": "ok", "turns": turns, "senses": senses})
	}
	encoded, err := json.Marshal(reports)
	return string(encoded), err
}
