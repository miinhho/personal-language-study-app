package relay

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

func TestRelayTargetIsClaimedOnceAcrossConnections(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "study.sqlite")
	first, err := database.Open(ctx, path)
	check(t, err)
	defer first.Close()
	second, err := database.Open(ctx, path)
	check(t, err)
	defer second.Close()
	start := make(chan struct{})
	result := make(chan error, 2)
	for i, db := range []*sql.DB{first, second} {
		go func() {
			<-start
			result <- bindTarget(ctx, db, "demo-study", []string{"a", "b"}[i])
		}()
	}
	close(start)
	a, b := <-result, <-result
	if a != nil {
		a, b = b, a
	}
	if a != nil || !errors.Is(b, errTargetMismatch) {
		t.Fatalf("expected one owner, got %v and %v", a, b)
	}
}

func TestRelayRejectsDifferentTargetBeforeAnyTransfer(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	t.Setenv("FIRESTORE_EMULATOR_HOST", "")
	path := filepath.Join(t.TempDir(), "study.sqlite")
	db, err := database.Open(ctx, path)
	check(t, err)
	if err := Sync(ctx, db, "demo-wrong", "owner"); err == nil {
		t.Fatal("accepted missing emulator")
	}
	check(t, bindTarget(ctx, db, "demo-study", "owner"))
	check(t, db.Close())
	db, err = database.Open(ctx, path)
	check(t, err)
	defer db.Close()
	// A mismatch must fail locally even with a valid but offline endpoint.
	t.Setenv("FIRESTORE_EMULATOR_HOST", "127.0.0.1:1")
	if err := Sync(ctx, db, "demo-other", "owner"); !errors.Is(err, errTargetMismatch) {
		t.Fatal("project changed", err)
	}
	if err := Run(ctx, db, "demo-study", "other"); !errors.Is(err, errTargetMismatch) {
		t.Fatal("listener owner changed", err)
	}
	if _, err := RedeliverUnread(ctx, db, "demo-study", "other"); !errors.Is(err, errTargetMismatch) {
		t.Fatal("redelivery owner changed", err)
	}
	check(t, bindTarget(ctx, db, "demo-study", "owner"))
}

func TestRestoredDatabaseKeepsRelayTarget(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	path, backup, restored := filepath.Join(dir, "study.sqlite"), filepath.Join(dir, "backup.sqlite"), filepath.Join(dir, "restored.sqlite")
	db, err := database.Open(ctx, path)
	check(t, err)
	defer db.Close()
	check(t, bindTarget(ctx, db, "demo-study", "owner"))
	check(t, database.Backup(ctx, path, backup))
	check(t, database.Restore(ctx, backup, restored))
	copyDB, err := database.Open(ctx, restored)
	check(t, err)
	defer copyDB.Close()
	var pending bool
	check(t, copyDB.QueryRow("SELECT EXISTS(SELECT 1 FROM pc_restore_guard)").Scan(&pending))
	if !pending {
		t.Fatal("a bound backup before the first batch must check for newer transfers")
	}
	if err := bindTarget(ctx, copyDB, "demo-other", "owner"); !errors.Is(err, errTargetMismatch) {
		t.Fatal("restore lost original target", err)
	}
	check(t, bindTarget(ctx, copyDB, "demo-study", "owner"))
}
