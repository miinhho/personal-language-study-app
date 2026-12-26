package generator

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestApprovedPracticeResumesWithFiveCallDailyBudget(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	path := filepath.Join(t.TempDir(), "study.sqlite")
	db := studyDB(t, path)
	budget := errors.New("daily budget exhausted")
	used, reviews, annotations := 0, 0, 0
	src := StockSource{Planned: true,
		BeforeGroup: func(n int) error {
			if used+n > 5 {
				return budget
			}
			return nil
		},
		Request: func(_ context.Context, prompt string) (string, error) {
			used++
			reviews++
			return "", errors.New("unexpected review")
		},
		Annotate: func(_ context.Context, prompt string) (string, error) {
			used++
			annotations++
			return `{"index":0,"translations":{"0":null},"chunks":[],"add":[]}`, nil
		},
	}
	src.Request = func(_ context.Context, prompt string) (string, error) {
		used++
		reviews++
		switch {
		case strings.Contains(prompt, "Editorial data:"):
			return batchEditorAccept(t, draft), nil
		case strings.Contains(prompt, "Review data:"):
			return approvalForPrompt(t, prompt, ""), nil
		case strings.Contains(prompt, "Release data:"):
			return releaseApproval(1), nil
		case strings.HasPrefix(prompt, "Plan "):
			return sceneTestJSON(t, testSceneBrief("교통", "")), nil
		default:
			return plannedLines(t, draft), nil
		}
	}
	if err := src.Refill(ctx, db, lex, "en", 1, 1); !errors.Is(err, budget) {
		t.Fatalf("first day: %v", err)
	}
	if used != 5 || reviews != 5 || annotations != 0 {
		t.Fatalf("first day calls: %d %d %d", used, reviews, annotations)
	}
	if count, err := database.Unread(ctx, db, "en"); err != nil || count != 0 {
		t.Fatalf("unproved publication: %d %v", count, err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = studyDB(t, path)
	used = 0
	if err := src.Refill(ctx, db, lex, "en", 1, 1); err != nil {
		t.Fatalf("next day: %v", err)
	}
	if reviews != 5 || annotations != 1 || used != 1 {
		t.Fatalf("resume calls: %d %d %d", used, reviews, annotations)
	}
	if count, err := database.Unread(ctx, db, "en"); err != nil || count != 1 {
		t.Fatalf("publication: %d %v", count, err)
	}
}

func TestApprovalSelectionUsesOnlyFrozenFocus(t *testing.T) {
	items := []wire.Practice{
		{ID: "a", Category: "교통", Situation: "기차를 확인한다", Lines: []wire.Line{{Uses: []wire.Usage{{Sense: "rail"}, {Sense: "tram"}}}}},
		{ID: "b", Category: "여행", Situation: "노면전차를 확인한다", Lines: []wire.Line{{Uses: []wire.Usage{{Sense: "tram"}}}}},
	}
	focus := map[string][]string{"a": {"rail"}, "b": {"tram"}}
	if got := selectApprovalFocus(items, focus, nil, 2); len(got) != 2 || got[0] != 0 || got[1] != 1 {
		t.Fatalf("optional tram collided with B's focus: %v", got)
	}
	if got := selectApprovalFocus(items, focus, map[string]bool{"rail": true}, 2); len(got) != 1 || got[0] != 1 {
		t.Fatalf("optional tram rescued stale A: %v", got)
	}
	if len(items[0].Lines[0].Uses) != 2 {
		t.Fatal("selection modified approved annotations")
	}
}

func TestApprovalCheckpointRequiresSameListenerPolicy(t *testing.T) {
	ctx := t.Context()
	db := studyDB(t, filepath.Join(t.TempDir(), "study.sqlite"))
	if ok, err := database.ReserveGeneration(ctx, db, "en", "owner", 1); err != nil || !ok {
		t.Fatal(ok, err)
	}
	const payload = `{"group":1}`
	if err := database.StageReview(ctx, db, "en", "owner", payload); err != nil {
		t.Fatal(err)
	}
	r := reviewSession{db: db, lang: "en", owner: "owner", payload: payload}
	if err := r.saveApproval(ctx, []wire.Practice{{ID: "a", Lang: "en"}}, nil); err != nil {
		t.Fatal(err)
	}
	if a, err := loadApproval(ctx, db, "en", "owner", payload, false); err != nil || a == nil {
		t.Fatal(a, err)
	}
	if a, err := loadApproval(ctx, db, "en", "owner", payload, true); err != nil || a != nil {
		t.Fatal(a, err)
	}
}

func TestOldReviewPolicyCheckpointsAreNotReused(t *testing.T) {
	ctx := t.Context()
	db := studyDB(t, filepath.Join(t.TempDir(), "study.sqlite"))
	if ok, err := database.ReserveGeneration(ctx, db, "en", "owner", 1); err != nil || !ok {
		t.Fatal(ok, err)
	}
	const payload = `{"group":1}`
	if err := database.StageReview(ctx, db, "en", "owner", payload); err != nil {
		t.Fatal(err)
	}
	oldApproval := fmt.Sprintf("%x", sha256.Sum256([]byte("approval-v2:false:"+payload)))
	if err := database.SaveReviewCheckpoint(ctx, db, "en", "owner", payload, "approved", oldApproval, `{"items":[{"id":"a","lang":"en"}]}`); err != nil {
		t.Fatal(err)
	}
	if a, err := loadApproval(ctx, db, "en", "owner", payload, false); err != nil || a != nil {
		t.Fatalf("old approval reused: %v %v", a, err)
	}
	data := []byte(`{"Items":[],"Decisions":[],"Patches":[]}`)
	oldCorrection := fmt.Sprintf("%x", sha256.Sum256(append([]byte("corrections-v1:"), data...)))
	if err := database.SaveReviewCheckpoint(ctx, db, "en", "owner", payload, "approved", oldCorrection, `{"lines":[],"decisions":[]}`); err != nil {
		t.Fatal(err)
	}
	if raw, err := database.ReviewCheckpoint(ctx, db, "en", "owner", payload, "approved", reviewPolicyDigest("corrections", data)); err != nil || raw != "" {
		t.Fatalf("old correction reused: %q %v", raw, err)
	}
}
