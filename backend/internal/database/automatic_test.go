package database

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"
)

func TestDailyBackupsRetryWithoutReplacingBlockedDestination(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "개인 자료.sqlite")
		db, err := Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		dir := path + ".backups"
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(dir, time.Now().Format(backupName))
		if err := os.WriteFile(dst, []byte("manual"), 0600); err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go RunBackups(ctx, path)
		synctest.Wait()
		if content, err := os.ReadFile(dst); err != nil || string(content) != "manual" {
			t.Fatalf("replaced existing file: %v", err)
		}
		if err := os.Remove(dst); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Minute)
		synctest.Wait()
		if !isSnapshot(ctx, dst) {
			t.Fatal("no usable backup after destination became available")
		}
		time.Sleep(24 * time.Hour)
		synctest.Wait()
		if !isSnapshot(ctx, filepath.Join(dir, time.Now().Format(backupName))) {
			t.Fatal("no backup after local date changed")
		}
		cancel()
		synctest.Wait()
	})
}

func TestDailyBackupRetainsSevenSuccessfulDaysAndRestoresFirstSnapshot(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "live.sqlite")
	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	dir := path + ".backups"
	first := time.Date(2026, 12, 24, 0, 0, 0, 0, time.Local)
	name := func(day int) string { return first.AddDate(0, 0, day).Format(backupName) }
	file := func(day int) string { return filepath.Join(dir, name(day)) }
	for i := range 7 {
		if _, err := db.Exec("INSERT INTO events(id,payload,received_at) VALUES (?, '{}', ?)", i, i); err != nil {
			t.Fatal(err)
		}
		if err := dailyBackup(ctx, path, name(i)); err != nil {
			t.Fatal(err)
		}
	}
	manual := filepath.Join(dir, "study-2025-01-01.sqlite")
	if err := Backup(ctx, path, manual); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file(7)+"-wal", nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := dailyBackup(ctx, path, name(7)); err == nil {
		t.Fatal("published a snapshot despite a conflicting sidecar")
	}
	if !isSnapshot(ctx, file(0)) {
		t.Fatal("a failed day evicted the oldest backup")
	}
	if err := dailyBackup(ctx, path, name(8)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DELETE FROM events"); err != nil {
		t.Fatal(err)
	}
	// A restart must not replace today's snapshot with a changed live DB.
	if err := dailyBackup(ctx, path, name(8)); err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{0, 7} {
		if _, err := os.Stat(file(i)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unexpected snapshot for day %d: %v", i, err)
		}
	}
	for _, backup := range []string{manual, file(1), file(2), file(3), file(4), file(5), file(6), file(8)} {
		if !isSnapshot(ctx, backup) {
			t.Fatalf("missing backup %s", backup)
		}
	}
	dst := filepath.Join(t.TempDir(), "restored.sqlite")
	if err := Restore(ctx, file(8), dst); err != nil {
		t.Fatal(err)
	}
	recovered, err := Open(ctx, dst)
	if err != nil {
		t.Fatal(err)
	}
	defer recovered.Close()
	var events int
	var held bool
	err = recovered.QueryRow(`SELECT count(*), EXISTS(SELECT 1 FROM generation_recovery WHERE resume_after IS NULL) FROM events`).Scan(&events, &held)
	if err != nil || events != 7 || !held {
		t.Fatalf("restored events=%d hold=%v: %v", events, held, err)
	}
}

func TestDamagedSnapshotCannotEvictARestorableBackup(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "live.sqlite")
	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	first := time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)
	name := func(day int) string { return first.AddDate(0, 0, day).Format(backupName) }
	for day := range 7 {
		if err := dailyBackup(ctx, path, name(day)); err != nil {
			t.Fatal(err)
		}
	}
	broken := filepath.Join(path+".backups", name(6))
	copyDB, err := connect(broken, "mode=rw&_foreign_keys=off")
	if err != nil {
		t.Fatal(err)
	}
	_, err = copyDB.Exec("INSERT INTO tags VALUES ('missing', 'no practice')")
	if closeErr := copyDB.Close(); err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	if err := dailyBackup(ctx, path, name(6)); err == nil {
		t.Fatal("restart accepted a snapshot with orphaned tags")
	}
	if err := dailyBackup(ctx, path, name(7)); err != nil {
		t.Fatal(err)
	}
	oldest := filepath.Join(path+".backups", name(0))
	if err := Restore(ctx, oldest, filepath.Join(t.TempDir(), "recovered.sqlite")); err != nil {
		t.Fatalf("oldest valid backup unavailable: %v", err)
	}
}

func TestUpdateRetentionOnlyRotatesVerifiedSnapshotsOfThisDatabase(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "개인[1].sqlite")
	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	stamped := func(stamp string) string { return path + ".before-" + stamp + ".sqlite" }
	oldest := stamped("20250101-120000-000")
	first := stamped("20250102-120000-100")
	second := stamped("20250102-120000-101")
	broken := stamped("20250103-120000-000")
	active := stamped("20250104-120000-000")
	protected := []string{
		stamped("20991231-235959-999"), stamped("20240231-120000-000"),
		stamped("20240101-120000-10"), stamped("20240101-120000.100"),
		path + ".first-day.sqlite", path + ".other.before-20230101-120000-000.sqlite",
	}
	for _, file := range append([]string{oldest, first, second, active}, protected...) {
		if err := Backup(ctx, path, file); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{broken, active + "-wal"} {
		if err := os.WriteFile(file, []byte("preserve"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// A damaged source must never cause retirement of its usable backups.
	other := path + ".bad"
	if err := os.WriteFile(other, []byte("not a database"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, stamp := range []string{"20250101-110000-000", "20250102-110000-000", "20250103-110000-000"} {
		if err := Backup(ctx, path, other+".before-"+stamp+".sqlite"); err != nil {
			t.Fatal(err)
		}
	}
	if err := PruneUpdateBackups(ctx, other); err == nil {
		t.Fatal("accepted unrelated source")
	}
	if !isSnapshot(ctx, other+".before-20250101-110000-000.sqlite") {
		t.Fatal("damaged source evicted a valid backup")
	}
	if err := PruneUpdateBackups(ctx, path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(oldest); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("oldest snapshot not rotated: %v", err)
	}
	for _, file := range append(protected, first, second, broken, active, active+"-wal") {
		if _, err := os.Stat(file); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{first, second} {
		if err := Restore(ctx, file, filepath.Join(t.TempDir(), "recovered.sqlite")); err != nil {
			t.Fatal(err)
		}
	}
}
