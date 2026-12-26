package generator

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestCorrectedDraftResumesAfterFiveCallWindow(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	db := studyDB(t, filepath.Join(t.TempDir(), "study.sqlite"))
	if ok, err := database.ReserveGeneration(ctx, db, "en", "owner", 1); err != nil || !ok {
		t.Fatal(ok, err)
	}
	const payload = `{"group":1}`
	if err := database.StageReview(ctx, db, "en", "owner", payload); err != nil {
		t.Fatal(err)
	}
	used, corrections, listeners, releases := 0, 0, 0, 0
	budget := errors.New("daily budget")
	src := StockSource{Planned: true, BeforeGroup: func(n int) error {
		if used+n > 5 {
			return budget
		}
		return nil
	}, Listen: func(_ context.Context, prompt string) (string, error) {
		used++
		listeners++
		if listeners == 1 {
			return "[]", nil
		}
		return "[" + listenerFixture(t, 0, "기차를 확인하고 탑승 위치를 묻는다.") + "]", nil
	}, Request: func(_ context.Context, prompt string) (string, error) {
		used++
		switch {
		case strings.Contains(prompt, "Correction data:"):
			corrections++
			if corrections > 1 {
				return `{"edits":[{"line":0,"field":"translation","value":"우리 열차야!"}]}`, nil
			}
			return `{"edits":[{"line":0,"field":"translation","value":"우리 기차다!"}]}`, nil
		case strings.Contains(prompt, "Review data:"):
			return `[{"index":0,"accepted":true,"reason":""}]`, nil
		case strings.Contains(prompt, "Release data:"):
			releases++
			if releases == 1 {
				return "[]", nil
			}
			return releaseApproval(1), nil
		}
		return "", errors.New("unexpected request")
	}}
	for day := 0; day < 2; day++ {
		used = 0
		p, err := ParseDraft(ctx, lex, draft, "en")
		if err != nil {
			t.Fatal(err)
		}
		// Parsing allocates a new identity and timestamp on each attempt.
		run := src.session(db, "en", "run")
		run.owner, run.payload, run.slots = "owner", payload, 1
		items, decisions := []wire.Practice{p}, []string{"교정: 번역 수정"}
		if err := run.applyCorrections(ctx, lex, items, decisions); err != nil {
			t.Fatal(err)
		}
		_, err = run.judge(ctx, items, nil)
		if day == 0 && !errors.Is(err, budget) || day == 1 && err != nil {
			t.Fatalf("day %d: %v", day, err)
		}
		if items[0].Lines[0].Translation != "우리 기차다!" {
			t.Fatal("corrected text changed")
		}
	}
	if corrections != 1 || listeners != 2 || releases != 2 || used != 1 {
		t.Fatalf("corrections %d listeners %d releases %d second-day calls %d", corrections, listeners, releases, used)
	}
}
