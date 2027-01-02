package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func isolateDemoConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("FIRESTORE_EMULATOR_HOST", "")
}

func TestRedeliveryRequiresExplicitExistingDatabaseAndDestination(t *testing.T) {
	isolateDemoConfig(t)
	db := filepath.Join(t.TempDir(), "missing.sqlite")
	for _, args := range [][]string{
		{"-redeliver-unread", "-project", "demo-study", "-owner", "study-owner"},
		{"-redeliver-unread", "-db", db, "-owner", "study-owner"},
		{"-redeliver-unread", "-db", db, "-project", "demo-study"},
		{"-redeliver-unread", "-db", db, "-project", "demo-study", "-owner", " "},
	} {
		if err := run(t.Context(), args); err == nil || !strings.Contains(err.Error(), "explicit") {
			t.Fatalf("expected explicit target error for %v, got %v", args, err)
		}
	}
	if err := run(t.Context(), []string{"-redeliver-unread", "-db", db, "-project", "demo-study", "-owner", "study-owner"}); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if err := run(t.Context(), []string{"-redeliver-unread", "-sync"}); err == nil || !strings.Contains(err.Error(), "exactly one") {
		t.Fatal(err)
	}
	if _, err := os.Stat(db); !os.IsNotExist(err) {
		t.Fatalf("created missing database: %v", err)
	}
}

func TestDemoSyncRequiresExplicitDatabaseBeforeOpeningDefault(t *testing.T) {
	isolateDemoConfig(t)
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

func TestImportReadsLanguageOnlyFromJSON(t *testing.T) {
	for _, lang := range []string{"en", "ja"} {
		err := run(t.Context(), []string{"-lang", lang, "-import", "example.json", "-lexicon", "missing.sqlite"})
		if err == nil || !strings.Contains(err.Error(), "Omit -lang") {
			t.Fatal(err)
		}
	}
}

func TestEnrichmentRequiresExplicitDestinationImportAndAdapter(t *testing.T) {
	for _, args := range [][]string{
		{"-enrich", "-db", "missing.sqlite", "-check"},
		{"-enrich", "-import", "example.json", "--", "adapter"},
		{"-enrich", "-db", "missing.sqlite", "-import", "example.json"},
	} {
		if err := run(t.Context(), args); err == nil || !strings.Contains(err.Error(), "-enrich requires") {
			t.Fatalf("%v: %v", args, err)
		}
	}
}

func TestLearningStatsNeverCreatesDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.sqlite")
	if err := run(t.Context(), []string{"-learning-stats", "-db", path, "-lang", "ja"}); err == nil {
		t.Fatal("read report from missing database")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected report database: %v", err)
	}
}
