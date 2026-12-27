package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestRestoreRequiresConfirmationAndNeverRunsStaleDraft(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	src, backup, path := filepath.Join(dir, "original.db"), filepath.Join(dir, "backup.db"), filepath.Join(dir, "restored.db")
	live, err := database.Open(ctx, src)
	if err != nil {
		t.Fatal(err)
	}
	defer live.Close()
	today := time.Now()
	clock := func() time.Time { return today }
	day := today.Format(time.DateOnly)
	lex := soakLexicon(t)
	a := &serverAdapter{lang: "en"}
	if err := dailyPass(ctx, live, lex, "en", maintenanceSource(live, "en", 1, a.generate, clock)); !errors.Is(err, errDailyCalls) {
		t.Fatalf("failed to stage an incomplete plan: %v", err)
	}
	if err := database.Backup(ctx, src, backup); err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, []string{"-db", path, "-restore", backup}); err != nil {
		t.Fatal(err)
	}
	if err := publication.GenerationReady(ctx, live, day); err != nil {
		t.Fatal(err)
	}
	recovered, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer recovered.Close()
	for _, mode := range []string{"-daily", "-maintain"} {
		bounded, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := run(bounded, []string{"-db", path, "-lexicon", "missing.sqlite", mode, "--", "unused"})
		cancel()
		if !errors.Is(err, publication.ErrRestored) {
			t.Fatalf("%s executed on restore: %v", mode, err)
		}
	}
	// An existing job can bypass quota calculation, so guard the publisher too.
	source := maintenanceSource(recovered, "en", 40, a.generate, clock)
	if err := source.Daily(ctx, recovered, nil, "en"); !errors.Is(err, publication.ErrRestored) {
		t.Fatal(err)
	}
	for lang, settings := range map[string]wire.Generation{"en": {Daily: 0, UnreadLimit: 9}, "ja": {Daily: 1, UnreadLimit: 15}} {
		event := wire.Event{Kind: "generation", ID: "resend_" + lang, Lang: lang, Day: day, At: today.UnixMilli(), Generation: &settings}
		raw, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		if err := delivery.StoreEvent(ctx, recovered, event.ID, string(raw)); err != nil {
			t.Fatal(err)
		}
	}
	var status strings.Builder
	if err := printSettings(ctx, recovered, day, &status); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"paused after restore", "en daily/unread limit: today=3/21 latest=0/9", "ja daily/unread limit: today=3/21 latest=1/15"} {
		if !strings.Contains(status.String(), want) {
			t.Fatalf("missing %q in %s", want, status.String())
		}
	}
	resume := func(en, ja string) error {
		return run(ctx, []string{"-db", path, "-resume-generation", "-confirm-en", en, "-confirm-ja", ja})
	}
	if resume("3/21", "1/15") == nil || resume("0/9", "3/21") == nil {
		t.Fatal("mismatched confirmation accepted")
	}
	if err := publication.GenerationReady(ctx, recovered, day); !errors.Is(err, publication.ErrRestored) {
		t.Fatal(err)
	}
	if err := resume("0/9", "1/15"); err != nil {
		t.Fatal(err)
	}
	if err := resume("0/9", "1/15"); err == nil {
		t.Fatal("already confirmed")
	}
	if err := dailyPass(ctx, recovered, lex, "en", source); !errors.Is(err, publication.ErrDeferred) {
		t.Fatal(err)
	}
	if calls, err := publication.DailyCallsForDay(ctx, recovered, "en", day); err != nil || calls != 1 {
		t.Fatal(calls, err)
	}
	tomorrow := func() time.Time { return today.AddDate(0, 0, 1) }
	source.Now = tomorrow
	if err := dailyPass(ctx, recovered, "missing.sqlite", "en", source); err != nil {
		t.Fatal(err)
	}
	if a.productions != 1 || a.reviews != 0 || a.checks != 0 {
		t.Fatal("paused language ran a stale draft")
	}
	if p, err := publication.PendingReview(ctx, recovered, "en"); err != nil || p != "" {
		t.Fatal(p, err)
	}
	ja := &serverAdapter{lang: "ja"}
	if err := dailyPass(ctx, recovered, lex, "ja", maintenanceSource(recovered, "ja", 40, ja.generate, tomorrow)); err != nil {
		t.Fatal(err)
	}
	if ja.productions != 1 || ja.reviews != 1 || ja.checks != 1 {
		t.Fatal(ja)
	}
	if err := publication.GenerationReady(ctx, recovered, day); !errors.Is(err, publication.ErrDeferred) {
		t.Fatal(err)
	}
}

func TestResumeRequiresExplicitExistingDBAndBothSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.sqlite")
	for _, args := range [][]string{
		{"-resume-generation", "-confirm-en", "3/21", "-confirm-ja", "0/1"},
		{"-resume-generation", "-db", path, "-confirm-en", "3/21"},
		{"-resume-generation", "-db", path, "-confirm-en", "3/21", "-confirm-ja", "0/1"},
		{"-resume-generation", "-db", path, "-confirm-en", "3/21x", "-confirm-ja", "0/1"},
		{"-check", "-db", path, "-confirm-en", "3/21"},
	} {
		if err := run(t.Context(), args); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}
