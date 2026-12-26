package generator

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

func TestInterruptedReviewResumesWithoutGeneratingOrPublishingEarly(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	path := filepath.Join(t.TempDir(), "pc.db")
	db := studyDB(t, path)
	generated, releases := 0, 0
	offline := errors.New("offline")
	var budgets []int
	source := StockSource{
		BeforeGroup: func(calls int) error { budgets = append(budgets, calls); return nil },
		Request: func(_ context.Context, prompt string) (string, error) {
			switch {
			case strings.Contains(prompt, "Release data:"):
				releases++
				if releases == 1 {
					return "", offline
				}
				if releases == 2 {
					return "[]", nil
				}
				return releaseApproval(1), nil
			case strings.Contains(prompt, "Editorial data:"):
				return batchEditorAccept(t, draft), nil
			case strings.Contains(prompt, "dictionaryGloss"):
				return `[{"index":0,"accepted":true,"reason":""}]`, nil
			default:
				generated++
				return draft, nil
			}
		},
	}
	var staged string
	for i := 0; i < 3; i++ {
		err := source.Refill(ctx, db, lex, "en", 1, 1)
		if i == 0 && !errors.Is(err, offline) || i == 1 && (err == nil || !strings.Contains(err.Error(), "release entries")) || i == 2 && err != nil {
			t.Fatalf("attempt %d: %v", i, err)
		}
		pending, err := database.PendingReview(ctx, db, "en")
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			staged = pending
		}
		if i < 2 && (pending == "" || pending != staged) || i == 2 && pending != "" {
			t.Fatal("unexpected pending payload")
		}
		var practices, outbox int
		if err := db.QueryRow("SELECT (SELECT count(*) FROM practices),(SELECT count(*) FROM outbox)").Scan(&practices, &outbox); err != nil {
			t.Fatal(err)
		}
		if practices != i/2 || outbox != i/2 {
			t.Fatalf("attempt %d: %d practices, %d messages", i, practices, outbox)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		db = studyDB(t, path)
	}
	if generated != 1 || releases != 3 || len(budgets) != 3 || budgets[0] != 4 || budgets[1] != 3 || budgets[2] != 3 {
		t.Fatalf("generations %d releases %d budgets %v", generated, releases, budgets)
	}
}
func TestFinalRejectionTriggersReplacementBeforePublication(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	db := studyDB(t, filepath.Join(t.TempDir(), "pc.db"))
	reviews := 0
	err := Refill(ctx, db, lex, "en", 1, 1, func(_ context.Context, prompt string) (string, error) {
		switch {
		case strings.Contains(prompt, "Release data:"):
			reviews++
			if reviews == 1 {
				verdict := strings.Replace(releaseApproval(1), `"accepted":true,"reason":""`, `"accepted":false,"reason":"화자가 뒤바뀜"`, 1)
				return strings.Replace(verdict, `"ok":true`, `"ok":false`, 1), nil
			}
			return releaseApproval(1), nil
		case strings.Contains(prompt, "Editorial data:"):
			return batchEditorAccept(t, draft), nil
		case strings.Contains(prompt, "dictionaryGloss"):
			return `[{"index":0,"accepted":true,"reason":""}]`, nil
		default:
			if reviews > 0 {
				if !strings.Contains(prompt, "화자가 뒤바뀜") {
					t.Fatal("replacement lost rejection feedback")
				}
				var n int
				if err := db.QueryRow("SELECT count(*) FROM outbox").Scan(&n); err != nil || n != 0 {
					t.Fatalf("rejected practice leaked: %d %v", n, err)
				}
				return strings.Replace(draft, "Let's go!", "Hurry!", 1), nil
			}
			return draft, nil
		}
	})
	if err != nil || reviews != 2 {
		t.Fatalf("reviews=%d: %v", reviews, err)
	}
	var payload string
	if err := db.QueryRow("SELECT payload FROM outbox").Scan(&payload); err != nil || !strings.Contains(payload, "Hurry!") {
		t.Fatalf("missing replacement: %s %v", payload, err)
	}
}

func TestStaleReviewIsDiscardedBeforeEditing(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	db := studyDB(t, filepath.Join(t.TempDir(), "pc.db"))
	if ok, err := database.ReserveGeneration(ctx, db, "en", "old", 1); err != nil || !ok {
		t.Fatal(err)
	}
	source := StockSource{Request: func(context.Context, string) (string, error) { return draft, nil }}
	_, _, err := source.prepare(ctx, db, nil, "en", "old", plan{Target: &reviewTarget{Sense: "rail", Lemma: "train"}}, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.ReleaseGeneration(ctx, db, "en", "old"); err != nil {
		t.Fatal(err)
	}
	stop := errors.New("new draft requested")
	err = Refill(ctx, db, lex, "en", 1, 1, func(_ context.Context, prompt string) (string, error) {
		if strings.Contains(prompt, "Editorial data:") {
			t.Fatal("reviewed an obsolete target")
		}
		return "", stop
	})
	if !errors.Is(err, stop) {
		t.Fatal(err)
	}
	if pending, err := database.PendingReview(ctx, db, "en"); err != nil || pending != "" {
		t.Fatalf("stale draft remained: %v", err)
	}
}

func TestEditorCannotCollapseRequestedCategories(t *testing.T) {
	for _, label := range []string{"교통", "업무"} {
		accepted, err := reviewGroup(t.Context(), lexicon(t), "en", plan{}, 2, "["+draft+","+newEnglish+"]", func(_ context.Context, prompt string) (string, error) {
			if strings.Contains(prompt, "Editorial data:") {
				return batchEditorAccept(t, draft, strings.Replace(newEnglish, "일상", label, 1)), nil
			}
			if strings.Contains(prompt, "집을 보러") {
				t.Fatal("invalid edited category reached review")
			}
			if strings.Contains(prompt, "Release data:") {
				return releaseApproval(1), nil
			}
			return `[{"index":0,"accepted":true,"reason":""}]`, nil
		})
		if len(accepted) != 1 || err == nil || !strings.Contains(err.Error(), "edited category") {
			t.Fatalf("label %s: %d accepted: %v", label, len(accepted), err)
		}
	}
}
