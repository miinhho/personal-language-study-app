package generator

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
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
