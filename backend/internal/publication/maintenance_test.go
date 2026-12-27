package publication

import (
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

func TestDailyBudgetPersistsAndIsAtomic(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "study.sqlite")
	first, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	second, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	const day = "2026-12-27"
	var charged atomic.Int32
	var workers sync.WaitGroup
	errs := make(chan error, 30)
	for i := range 30 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			db := first
			if i%2 != 0 {
				db = second
			}
			ok, err := ClaimDailyCallForDay(ctx, db, "en", day, 4)
			if err != nil {
				errs <- err
			} else if ok {
				charged.Add(1)
			}
		}()
	}
	workers.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if charged.Load() != 4 {
		t.Fatalf("charged=%d", charged.Load())
	}
	for _, pair := range [][2]string{{"ja", day}, {"en", "2026-12-28"}} {
		if ok, err := ClaimDailyCallForDay(ctx, second, pair[0], pair[1], 1); err != nil || !ok {
			t.Fatalf("independent budget %v: %v %v", pair, ok, err)
		}
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if n, err := DailyCallsForDay(ctx, reopened, "en", day); err != nil || n != 4 {
		t.Fatalf("restored=%d %v", n, err)
	}
	if ok, err := ClaimDailyCallForDay(ctx, reopened, "en", day, 4); err != nil || ok {
		t.Fatalf("restarted budget %v %v", ok, err)
	}
	for _, day := range []string{"", "2026-02-30", "2026-1-2"} {
		if _, err := ClaimDailyCallForDay(ctx, reopened, "en", day, 1); err == nil {
			t.Fatalf("accepted day %q", day)
		}
	}
}

func TestDailyBudgetSnapshot(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	path := filepath.Join(dir, "study.sqlite")
	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := ClaimDailyCallForDay(ctx, db, "ja", "2027-01-03", 1); err != nil || !ok {
		t.Fatalf("claim %v %v", ok, err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	backup, restored := filepath.Join(dir, "backup.sqlite"), filepath.Join(dir, "restored.sqlite")
	if err := database.Backup(ctx, path, backup); err != nil {
		t.Fatal(err)
	}
	if err := database.Restore(ctx, backup, restored); err != nil {
		t.Fatal(err)
	}
	copyDB, err := database.Open(ctx, restored)
	if err != nil {
		t.Fatal(err)
	}
	defer copyDB.Close()
	if n, err := DailyCallsForDay(ctx, copyDB, "ja", "2027-01-03"); err != nil || n != 1 {
		t.Fatalf("restored=%d %v", n, err)
	}
	if ok, err := ClaimDailyCallForDay(ctx, copyDB, "ja", "2027-01-03", 1); err != nil || ok {
		t.Fatalf("restored budget %v %v", ok, err)
	}
}
