package publication

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

func TestResponseStats(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for i := 20; i > 0; i-- {
		if err := appendStage(ctx, db, "en", "run", "acp_response", fmt.Sprintf(`{"role":"producer","result":"success","durationMs":%d}`, i*4000)); err != nil {
			t.Fatal(err)
		}
	}
	for _, failure := range []error{errors.New("private"), fmt.Errorf("wrapped: %w", context.DeadlineExceeded), context.Canceled} {
		callCtx := ctx
		if errors.Is(failure, context.DeadlineExceeded) {
			expired, cancel := context.WithTimeout(ctx, 0)
			defer cancel()
			callCtx = expired
		}
		_, err := Request(callCtx, db, "en", "run", "reviewer", "private", func(context.Context, string) (string, error) { return "", failure })
		if err != failure {
			t.Fatalf("provider error changed: %v", err)
		}
	}
	if err := RecordStage(ctx, db, "en", "run", "producer", "{}"); err != nil {
		t.Fatal(err)
	}
	stats, err := StageStats(ctx, db, "en")
	if err != nil || len(stats) != 2 || stats[0].Outputs != 1 || stats[1].Outputs != 0 {
		t.Fatalf("stats: %+v %v", stats, err)
	}
	if r := stats[0].Response; r == nil || r.SuccessRatePct != 100 || r.Successes != 20 || *r.P50 != 40000 || *r.P95 != 76000 {
		t.Fatalf("producer: %+v", r)
	}
	if r := stats[1].Response; r == nil || r.Calls != 2 || r.Errors != 1 || r.TimeoutRatePct != 50 || r.Timeouts != 1 || r.P50 != nil || r.P95 != nil {
		t.Fatalf("reviewer: %+v", r)
	}
	if _, err := db.Exec("CREATE TRIGGER broken BEFORE INSERT ON generation_history BEGIN SELECT RAISE(ABORT, 'broken'); END"); err != nil {
		t.Fatal(err)
	}
	got, err := Request(ctx, db, "en", "run", "producer", "private", func(context.Context, string) (string, error) { return "paid response", nil })
	if got != "paid response" || err != nil {
		t.Fatal(got, err)
	}
}
