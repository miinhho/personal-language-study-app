package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDemoSyncRequiresExplicitDatabaseBeforeOpeningDefault(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("FIRESTORE_EMULATOR_HOST", "")
	for _, args := range [][]string{
		{"-sync"},
		{"-serve", "-project", "demo-example", "-owner", "local-owner"},
	} {
		if err := run(t.Context(), args); err == nil || !strings.Contains(err.Error(), "-db") {
			t.Fatalf("%v without a DB: %v", args, err)
		}
	}
	root, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "language-study")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("demo command touched the default data directory: %v", err)
	}
}
