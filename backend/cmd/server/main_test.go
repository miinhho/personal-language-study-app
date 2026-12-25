package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

func TestMissingBackupSource(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "missing.sqlite")
	dst := filepath.Join(dir, "backup.sqlite")
	if err := run(t.Context(), []string{"-db", src, "-backup", dst}); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing source: %v", err)
	}
	for _, path := range []string{src, dst} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unexpected backup artifact %q: %v", path, err)
		}
	}
}

func TestOwnerRequiredOutsideEmulator(t *testing.T) {
	t.Setenv("FIRESTORE_EMULATOR_HOST", "127.0.0.1:8080")
	path := filepath.Join(t.TempDir(), "study.sqlite")
	for _, action := range []string{"-sync", "-serve"} {
		err := run(t.Context(), []string{"-db", path, "-project", "example", action})
		if err == nil || !strings.Contains(err.Error(), "-owner") {
			t.Fatalf("%s without owner: %v", action, err)
		}
	}
}

func TestSnapshot(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	src := filepath.Join(dir, "study.sqlite")
	dst := filepath.Join(dir, "백업 #1.sqlite")
	db, err := database.Open(ctx, src)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("INSERT INTO events VALUES ('id','{}',101)"); err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, []string{"-db", src, "-backup", dst}); err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, []string{"-db", src, "-backup", dst}); err == nil {
		t.Fatal("overwrote existing snapshot")
	}
	snapshot, err := database.Open(ctx, dst)
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Close()
	var stamp int
	if err := snapshot.QueryRow("SELECT received_at FROM events WHERE id='id'").Scan(&stamp); err != nil || stamp != 101 {
		t.Fatalf("committed WAL data missing: %v %d", err, stamp)
	}
}
