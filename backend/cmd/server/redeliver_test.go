package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRedeliveryRequiresExplicitExistingDatabaseAndDestination(t *testing.T) {
	db := filepath.Join(t.TempDir(), "missing.sqlite")
	for _, args := range [][]string{
		{"-redeliver-unread"},
		{"-redeliver-unread", "-db", db},
		{"-redeliver-unread", "-db", db, "-project", "demo-study"},
		{"-redeliver-unread", "-db", db, "-project", "demo-study", "-owner", "study-owner"},
		{"-redeliver-unread", "-sync"},
	} {
		if err := run(t.Context(), args); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	if _, err := os.Stat(db); !os.IsNotExist(err) {
		t.Fatalf("created missing database: %v", err)
	}
	if err := run(t.Context(), []string{"-redeliver-unread", "-db", db}); err == nil || !strings.Contains(err.Error(), "explicit") {
		t.Fatalf("missing explicit destination: %v", err)
	}
}
