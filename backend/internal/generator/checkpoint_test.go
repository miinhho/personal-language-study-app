package generator

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

func TestPlannedReviewResumesValidatedStages(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	path := filepath.Join(t.TempDir(), "study.sqlite")
	db := studyDB(t, path)
	offline := errors.New("release unavailable")
	var plans, drafts, editors, lexical, releases atomic.Int32
	source := StockSource{Planned: true, Request: func(_ context.Context, prompt string) (string, error) {
		switch {
		case strings.Contains(prompt, "Editorial data:"):
			editors.Add(1)
			return batchEditorAccept(t, draft), nil
		case strings.Contains(prompt, "Review data:"):
			lexical.Add(1)
			return `[{"index":0,"accepted":true,"reason":"","contrast":"두 대화에서 화자와 시점이 일치한다."}]`, nil
		case strings.Contains(prompt, "Release data:"):
			if releases.Add(1) == 1 {
				return "", offline
			}
			return releaseApproval(1), nil
		case strings.HasPrefix(prompt, "Plan "):
			plans.Add(1)
			return sceneTestJSON(t, testSceneBrief("교통", "")), nil
		default:
			drafts.Add(1)
			return plannedLines(t, draft), nil
		}
	}}
	if err := source.Refill(ctx, db, lex, "en", 1, 1); !errors.Is(err, offline) {
		t.Fatalf("interruption: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = studyDB(t, path)
	if err := source.Refill(ctx, db, lex, "en", 1, 1); err != nil {
		t.Fatalf("resume: %v", err)
	}
	if plans.Load() != 1 || drafts.Load() != 1 || editors.Load() != 1 || lexical.Load() != 1 || releases.Load() != 2 {
		t.Fatalf("calls: plan %d draft %d editor %d lexical %d release %d", plans.Load(), drafts.Load(), editors.Load(), lexical.Load(), releases.Load())
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM review_checkpoints").Scan(&count); err != nil || count != 0 {
		t.Fatalf("checkpoints after publication: %d %v", count, err)
	}
}

func TestCheckpointRequiresExactPromptAndValidResponse(t *testing.T) {
	ctx := t.Context()
	db := studyDB(t, filepath.Join(t.TempDir(), "study.sqlite"))
	if ok, err := database.ReserveGeneration(ctx, db, "en", "owner", 1); err != nil || !ok {
		t.Fatalf("reserve: %v %v", ok, err)
	}
	const payload = `{"group":1}`
	if err := database.StageReview(ctx, db, "en", "owner", payload); err != nil {
		t.Fatal(err)
	}
	calls := 0
	run := reviewSession{indexed: true, db: db, lang: "en", id: "run", owner: "owner", payload: payload,
		source: StockSource{Planned: true, Request: func(_ context.Context, prompt string) (string, error) {
			calls++
			if prompt == "invalid" {
				return `{}`, nil
			}
			return `{"ok":true}`, nil
		}}}
	validate := func(raw string) error {
		if raw != `{"ok":true}` {
			return errors.New("invalid response")
		}
		return nil
	}
	for _, prompt := range []string{"first", "first", "changed", "changed"} {
		if _, err := run.checkpointAsk(ctx, "editor", prompt, validate); err != nil {
			t.Fatal(err)
		}
	}
	// A pending v1 group also has stable review inputs even without scene indices.
	run.indexed = false
	if _, err := run.checkpointAsk(ctx, "editor", "changed", validate); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("expected two distinct prompt calls, got %d", calls)
	}
	if _, err := run.checkpointAsk(ctx, "editor", "invalid", validate); err == nil {
		t.Fatal("cached invalid response")
	}
	if _, err := run.checkpointAsk(ctx, "editor", "changed", validate); err != nil || calls != 3 {
		t.Fatalf("invalid response replaced good checkpoint: calls %d, %v", calls, err)
	}
}
