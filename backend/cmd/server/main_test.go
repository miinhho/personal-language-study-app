package main

import (
	"path/filepath"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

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
