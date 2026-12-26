package generator

import (
	"context"
	"errors"
	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCorrectManyValidatesAndRechecksEachDraft(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	p, err := ParseDraft(ctx, lex, draft, "en")
	if err != nil {
		t.Fatal(err)
	}
	var calls, budget int
	run := reviewSession{source: StockSource{
		BeforeGroup: func(n int) error { budget += n; return nil },
		Request: func(_ context.Context, prompt string) (string, error) {
			calls++
			switch {
			case strings.Contains(prompt, "Correction data:"):
				return `[{"index":2,"edits":[{"line":0,"field":"text","value":"금지"}]},{"index":0,"edits":[{"line":0,"field":"translation","value":"우리 기차다!"}]},{"index":1,"edits":[{"line":0,"field":"translation","value":"기차가 왔어요!"}]}]`, nil
			case strings.Contains(prompt, "Review data:"):
				if !strings.Contains(prompt, "우리 기차다!") || !strings.Contains(prompt, "기차가 왔어요!") {
					return "", errors.New("missing corrected drafts")
				}
				return `[{"index":0,"accepted":true,"reason":""},{"index":1,"accepted":false,"reason":"교정: 의미 오류"}]`, nil
			default:
				return "", errors.New("unexpected prompt")
			}
		},
	}}
	reasons := []string{"교정: 번역", "교정: 번역", "교정: 번역"}
	fixed, ok, err := run.correctMany(ctx, lex, []wire.Practice{p, p, p}, reasons)
	if !strings.Contains(reasons[1], "의미 오류") || reasons[0] != reasons[2] {
		t.Fatal("lost or misplaced recheck", reasons)
	}
	if err != nil || calls != 2 || budget != 3 || !ok[0] || ok[1] || ok[2] {
		t.Fatal(ok, calls, budget, err)
	}
	if fixed[0].Lines[0].Translation != "우리 기차다!" || fixed[1].Lines[0].Translation != p.Lines[0].Translation {
		t.Fatal("unapproved correction escaped")
	}
}

func TestPlannedFlowCorrectsThenRechecks(t *testing.T) {
	t.Setenv("STUDY_SCENE_PYTHON", "")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
	lex := lexicon(t)
	var plans, checks atomic.Int32
	var sourceReady atomic.Bool
	var preflight []int
	src := StockSource{Planned: true, BeforeGroup: func(n int) error { preflight = append(preflight, n); return nil }, Request: func(ctx context.Context, prompt string) (string, error) {
		switch {
		case strings.Contains(prompt, "Editorial data:"):
			if strings.Contains(prompt, "우리 기차야!") {
				return "", errors.New("writer translation leaked to editor")
			}
			sourceReady.Store(true)
			return batchEditorAccept(t, draft), nil
		case strings.Contains(prompt, "Review data:"):
			if strings.Contains(prompt, "기차 여행") {
				return "", errors.New("framing leaked into blind review")
			}
			if checks.Add(1) == 1 {
				if !sourceReady.Load() || !strings.Contains(prompt, "Independent readings") {
					return "", errors.New("missing independent source reading")
				}
				return `[{"index":0,"accepted":false,"reason":"교정: 첫 문장 번역 수정"}]`, nil
			}
			if !strings.Contains(prompt, "우리 기차다!") {
				return "", errors.New("correction not rechecked")
			}
			return `[{"index":0,"accepted":true,"reason":""}]`, nil
		case strings.Contains(prompt, "Correction data:"):
			return `{"edits":[{"line":0,"field":"translation","value":"우리 기차다!"}]}`, nil
		case strings.Contains(prompt, "Release data:"):
			if !strings.Contains(prompt, "우리 기차다!") || strings.Contains(prompt, "첫 문장 번역 수정") || strings.Contains(prompt, "분실물 보관 여부 확인") || !strings.Contains(prompt, "정보 확인하기") {
				return "", errors.New("judge saw wrong draft or verdict")
			}
			return releaseApproval(1), nil
		case strings.HasPrefix(prompt, "Plan "):
			if plans.Add(1) == 1 {
				return "[]", nil
			}
			return sceneTestJSON(t, testSceneBrief("교통", "")), nil
		default:
			return plannedLines(t, draft), nil
		}
	}}
	if err := src.Refill(ctx, db, lex, "en", 1, 1); err != nil {
		t.Fatal(err)
	}
	if plans.Load() != 2 || checks.Load() != 2 || len(preflight) != 3 || preflight[0] != 5 || preflight[2] != 3 {
		t.Fatalf("unexpected calls %d %d %v", plans.Load(), checks.Load(), preflight)
	}
	var payload string
	if err := db.QueryRow("select payload from outbox").Scan(&payload); err != nil || !strings.Contains(payload, "우리 기차다!") {
		t.Fatal(payload, err)
	}
	if scenes, err := database.RecentScenes(ctx, db, "en"); err != nil || len(scenes) != 1 || !strings.Contains(scenes[0], `"category":"교통"`) {
		t.Fatal(scenes, err)
	}
}

func TestResumeLegacyDraftUnderPlannedPolicy(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
	stop := errors.New("interrupted")
	err := Refill(ctx, db, lex, "en", 1, 1, func(_ context.Context, prompt string) (string, error) {
		if strings.Contains(prompt, "Editorial data:") {
			return "", stop
		}
		return draft, nil
	})
	if !errors.Is(err, stop) {
		t.Fatal(err)
	}
	s := StockSource{Planned: true, Request: func(_ context.Context, prompt string) (string, error) {
		switch {
		case strings.Contains(prompt, "Release data:"):
			return releaseApproval(1), nil
		case strings.Contains(prompt, "Editorial data:"):
			return `[{"index":0,"accepted":true,"reason":"","title":"기차 여행","category":"교통","situation":"기차를 기다리며"}]`, nil
		case strings.Contains(prompt, "Review data:"):
			return `[{"index":0,"accepted":true,"reason":""}]`, nil
		default:
			return "", errors.New("regenerated legacy draft")
		}
	}}
	if err := s.Refill(ctx, db, lex, "en", 1, 1); err != nil {
		t.Fatal(err)
	}
	if scenes, err := database.RecentScenes(ctx, db, "en"); err != nil || len(scenes) != 0 {
		t.Fatal(scenes, err)
	}
}

func TestSceneNeighborsExcludeSelfAndPreserveOppositeIntents(t *testing.T) {
	got, err := nearestGoals([]string{"a", "b", "c", "d"}, 1, [][]float64{{.8, .7, .99, .91, 1}})
	if err != nil || strings.Join(got, "") != "cda" {
		t.Fatal(got, err)
	}
	if _, err := nearestGoals([]string{"a"}, 1, [][]float64{{1}}); err == nil {
		t.Fatal("accepted incomplete scores")
	}
}

func TestCorrectionBudgetKeepsDraft(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
	limit := errors.New("no reserve")
	s := StockSource{Planned: true, BeforeGroup: func(n int) error {
		if n == 3 {
			return limit
		}
		return nil
	}, Request: func(_ context.Context, prompt string) (string, error) {
		switch {
		case strings.HasPrefix(prompt, "Plan "):
			return sceneTestJSON(t, testSceneBrief("교통", "")), nil
		case strings.Contains(prompt, "Editorial data:"):
			return batchEditorAccept(t, draft), nil
		case strings.Contains(prompt, "Review data:"):
			return `[{"index":0,"accepted":false,"reason":"교정: 첫 줄 번역 오류"}]`, nil
		default:
			return plannedLines(t, draft), nil
		}
	}}
	if err := s.Refill(ctx, db, lex, "en", 1, 1); !errors.Is(err, limit) {
		t.Fatal(err)
	}
	if pending, err := database.PendingReview(ctx, db, "en"); err != nil || pending == "" {
		t.Fatal("lost staged correction", err)
	}
	if n, err := database.Unread(ctx, db, "en"); err != nil || n != 0 {
		t.Fatal("published before correction", err)
	}
}

func TestNewReviewTakesPriorityOverInterruptedGeneralDraft(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
	stop := errors.New("offline")
	if err := Refill(ctx, db, lex, "en", 1, 1, func(_ context.Context, prompt string) (string, error) {
		if strings.Contains(prompt, "Editorial data:") {
			return "", stop
		}
		return tramDialogue, nil
	}); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	p, err := Parse(ctx, lex, strings.NewReader(draft), "en")
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Save(ctx, db, p); err != nil {
		t.Fatal(err)
	}
	recordReview(t, db, p, 1)
	err = Refill(ctx, db, lex, "en", 1, 1, func(_ context.Context, prompt string) (string, error) {
		if !strings.Contains(prompt, `"target":{"sense":"rail"`) {
			t.Fatal("missed newly due review")
		}
		return "", stop
	})
	if !errors.Is(err, stop) {
		t.Fatal(err)
	}
}

func TestCorrectionHintIsIndependentlyRechecked(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	p, err := ParseDraft(ctx, lex, draft, "en")
	if err != nil {
		t.Fatal(err)
	}
	for _, approved := range []bool{true, false} {
		calls, budget := 0, 0
		run := StockSource{BeforeGroup: func(n int) error { budget += n; return nil }, Request: func(_ context.Context, prompt string) (string, error) {
			calls++
			if !strings.Contains(prompt, "Review data:") {
				return "", errors.New("unexpected extra correction call")
			}
			if calls == 1 {
				return `[{"index":0,"decision":"교정: 번역","edits":[{"line":0,"field":"translation","value":"우리 기차다!"}]}]`, nil
			}
			if !strings.Contains(prompt, "우리 기차다!") {
				return "", errors.New("missing proposed translation")
			}
			if approved {
				return `[{"index":0,"decision":"ok"}]`, nil
			}
			return `[{"index":0,"decision":"교정: 잘못된 번역"}]`, nil
		}}.session(nil, "en", "check")
		run.indexed = true
		items := []wire.Practice{p}
		reasons, err := run.initialLexical(ctx, lex, items)
		if err != nil {
			t.Fatal(err)
		}
		fixed, ok, err := run.correctMany(ctx, lex, items, reasons)
		if err != nil || calls != 2 || budget != 2 || ok[0] != approved || (fixed[0].Lines[0].Translation == "우리 기차다!") != approved || fixed[0].Lines[0].Text != p.Lines[0].Text {
			t.Fatal(fixed, ok, err, calls, budget)
		}
	}
}

func TestMixedCorrectionsKeepIdentityAcrossSubsetAndRecheck(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	a, err := ParseDraft(ctx, lex, draft, "en")
	if err != nil {
		t.Fatal(err)
	}
	b, c := a, a
	a.ID, b.ID, c.ID = "first", "second", "third"
	calls := 0
	run := StockSource{Request: func(_ context.Context, prompt string) (string, error) {
		calls++
		if strings.Contains(prompt, "Correction data:") {
			if !strings.Contains(prompt, `"id":"first"`) || strings.Contains(prompt, `"id":"second"`) || strings.Contains(prompt, `"id":"third"`) {
				return "", errors.New("incorrect fallback subset")
			}
			return `{"edits":[{"line":0,"field":"translation","value":"첫 번째 기차!"}]}`, nil
		}
		return `[{"index":2,"decision":"ok"},{"index":0,"decision":"교정: 다시 확인"},{"index":1,"decision":"ok"}]`, nil
	}}.session(nil, "en", "mixed")
	run.patches[a.ID] = `{"edits":[{"line":0,"field":"text","value":"원문 변경 금지"}]}`
	run.patches[b.ID] = `{"edits":[{"line":0,"field":"translation","value":"두 번째 기차!"}]}`
	run.patches[c.ID] = `{"edits":[{"line":0,"field":"translation","value":"세 번째 기차!"}]}`
	got, ok, err := run.correctMany(ctx, lex, []wire.Practice{a, b, c}, []string{"교정: 번역", "교정: 번역", "교정: 번역"})
	if err != nil || calls != 2 || !ok[0] || ok[1] || !ok[2] || got[0].Lines[0].Translation != "첫 번째 기차!" || got[1].Lines[0].Translation != b.Lines[0].Translation || got[2].Lines[0].Translation != "세 번째 기차!" {
		t.Fatal(got, ok, calls, err)
	}
}
