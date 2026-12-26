package database

import (
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/pressly/goose/v3"
)

func TestMaintenanceBudgetPersistsAndIsAtomic(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "study.sqlite")
	first, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := SetMaintenanceActive(ctx, first, "en", true); err != nil {
		t.Fatal(err)
	}
	if active, err := MaintenanceActive(ctx, second, "en"); err != nil || !active {
		t.Fatalf("active: %v %v", active, err)
	}
	if active, err := MaintenanceActive(ctx, second, "ja"); err != nil || active {
		t.Fatalf("other language: %v %v", active, err)
	}
	// Competing workers on separate SQLite connections share one limit.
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
			ok, err := ClaimDailyCall(ctx, db, "en", 4)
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
		t.Fatalf("charged %d, want 4", charged.Load())
	}
	if ok, err := ClaimDailyCall(ctx, second, "ja", 1); err != nil || !ok {
		t.Fatalf("independent language: %v %v", ok, err)
	}
	// A previous UTC day does not count against today's budget.
	if _, err := first.ExecContext(ctx, `INSERT INTO daily_call_budget VALUES('en',date('now','-1 day'),99)`); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	other, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if n, err := DailyCalls(ctx, other, "en"); err != nil || n != 4 {
		t.Fatalf("restored count %d: %v", n, err)
	}
	if ok, err := ClaimDailyCall(ctx, other, "en", 4); err != nil || ok {
		t.Fatalf("restarted budget: %v %v", ok, err)
	}
	if active, err := MaintenanceActive(ctx, other, "en"); err != nil || !active {
		t.Fatalf("restarted intent: %v %v", active, err)
	}
	if err := SetMaintenanceActive(ctx, other, "en", false); err != nil {
		t.Fatal(err)
	}
	if active, err := MaintenanceActive(ctx, other, "en"); err != nil || active {
		t.Fatalf("cleared intent: %v %v", active, err)
	}
}

func TestMaintenanceSnapshotAndMigration(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	path := filepath.Join(dir, "study.sqlite")
	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	// A version 3 database must acquire the new tables on restore.
	if _, err := db.ExecContext(ctx, `DROP TABLE chunks; DROP TABLE practice_tasks; DROP TABLE review_checkpoints; DROP TABLE generation_history; DROP TABLE daily_call_budget; DROP TABLE maintenance_state;
		DELETE FROM goose_db_version WHERE version_id>=4`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	backup, restored := filepath.Join(dir, "backup.sqlite"), filepath.Join(dir, "restored.sqlite")
	if err := Backup(ctx, path, backup); err != nil {
		t.Fatal(err)
	}
	if err := Restore(ctx, backup, restored); err != nil {
		t.Fatal(err)
	}
	db, err = Open(ctx, restored)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// Roll back migrations 008 through 004, then apply them again.
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, migrations)
	if err != nil {
		t.Fatal(err)
	}
	for range 5 {
		if _, err := provider.Down(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var remaining int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema
        WHERE name IN ('maintenance_state','daily_call_budget')`).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("rollback tables: %d %v", remaining, err)
	}
	if err := migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := SetMaintenanceActive(ctx, db, "ja", true); err != nil {
		t.Fatal(err)
	}
	if ok, err := ClaimDailyCall(ctx, db, "ja", 1); err != nil || !ok {
		t.Fatalf("claim: %v %v", ok, err)
	}
	backup2, restored2 := filepath.Join(dir, "backup2.sqlite"), filepath.Join(dir, "restored2.sqlite")
	if err := Backup(ctx, restored, backup2); err != nil {
		t.Fatal(err)
	}
	if err := Restore(ctx, backup2, restored2); err != nil {
		t.Fatal(err)
	}
	copyDB, err := Open(ctx, restored2)
	if err != nil {
		t.Fatal(err)
	}
	defer copyDB.Close()
	if active, err := MaintenanceActive(ctx, copyDB, "ja"); err != nil || !active {
		t.Fatalf("restored intent: %v %v", active, err)
	}
	if n, err := DailyCalls(ctx, copyDB, "ja"); err != nil || n != 1 {
		t.Fatalf("restored count: %d %v", n, err)
	}
	if ok, err := ClaimDailyCall(ctx, copyDB, "ja", 1); err != nil || ok {
		t.Fatalf("restored budget: %v %v", ok, err)
	}
}
