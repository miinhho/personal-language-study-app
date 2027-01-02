package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/acp"
	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestServiceNeverCreatesMissingStudyDatabase(t *testing.T) {
	isolateDemoConfig(t)
	path := filepath.Join(t.TempDir(), "absent.sqlite")
	for _, args := range [][]string{
		{"-run", "-project", "demo-study", "-owner", "study-owner"},
		{"-run", "-db", path, "-owner", "study-owner"},
		{"-run", "-db", path, "-project", "demo-study"},
		{"-run", "-db", path, "-project", "demo-study", "-owner", "study-owner"},
		{"-stop"},
	} {
		if err := run(t.Context(), args); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("service created a database: %v", err)
	}
}

func TestServiceWaitsForCurrentDaySyncBeforeFreezingEitherPlan(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lex := soakLexicon(t)
	at := testDay(1)
	a := &serverAdapter{}
	source := maintenanceSource(0, a.generate, func() time.Time { return at })
	var stock serviceStock
	if delay := stock.update(ctx, db, lex, source, func() error { return errors.New("offline") }); delay <= 0 {
		t.Fatal("offline refresh retried without backoff")
	}
	stock.update(ctx, db, lex, source, func() error {
		at = testDay(2)
		return nil
	})
	for _, day := range []int{1, 2} {
		for _, lang := range []string{"en", "ja"} {
			plan, err := publication.DailyPlan(ctx, db, lang, testDay(day).Format(time.DateOnly))
			if err != nil || plan != nil {
				t.Fatalf("froze a stale %s plan before sync: %+v %v", lang, plan, err)
			}
		}
	}
	refreshed := 0
	stock.update(ctx, db, lex, source, func() error {
		lang := []string{"en", "ja"}[refreshed]
		e := wire.Event{ID: "settings_" + lang, Lang: lang, Kind: "generation", At: testDay(1).UnixMilli(), Day: testDay(1).Format(time.DateOnly), Generation: &wire.Generation{Daily: refreshed, UnreadLimit: 5}}
		raw, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		refreshed++
		return delivery.StoreEvent(ctx, db, e.ID, string(raw))
	})
	for target, lang := range []string{"en", "ja"} {
		plan, err := publication.DailyPlan(ctx, db, lang, at.Format(time.DateOnly))
		if err != nil || plan == nil || len(plan.Assignments) != target || plan.Published != target {
			t.Fatalf("%s after sync: %+v %v", lang, plan, err)
		}
	}
	stock.update(ctx, db, lex, source, func() error {
		t.Fatal("completed day requested another refresh")
		return nil
	})
	if a.productions != 1 || a.reviews != 1 {
		t.Fatalf("unexpected model usage: %+v", a)
	}
}

func TestServiceProviderBackoffAppliesOnlyToFailedLanguage(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lex := soakLexicon(t)
	at := testDay(0)
	a := &serverAdapter{}
	first := true
	source := maintenanceSource(0, func(ctx context.Context, prompt string) (string, error) {
		if first {
			first = false
			return "", errAdapterOutage
		}
		return a.generate(ctx, prompt)
	}, func() time.Time { return at })
	var stock serviceStock
	synced := func() error { return nil }
	stock.update(ctx, db, lex, source, synced)
	at = at.Add(29 * time.Minute)
	stock.update(ctx, db, lex, source, synced)
	checkCalls := func(lang string, count int) {
		t.Helper()
		got, err := publication.DailyCallsForDay(ctx, db, lang, at.Format(time.DateOnly))
		if err != nil || got != count {
			t.Fatalf("%s: %d calls, want %d, err=%v", lang, got, count, err)
		}
	}
	checkCalls("en", 1)
	checkCalls("ja", 6)
	at = at.Add(time.Minute)
	stock.update(ctx, db, lex, source, synced)
	checkCalls("en", 7)
	checkCalls("ja", 6)
}

func TestMissingExecutablesKeepBothBudgetsIntact(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	db, err := database.Open(ctx, filepath.Join(dir, "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &serverAdapter{}
	source := maintenanceSource(0, a.generate, dayClock(0))
	lex := soakLexicon(t)
	stock := serviceStock{adapter: []string{filepath.Join(dir, "node.exe other-node.exe")}}
	stock.update(ctx, db, lex, source, func() error { return nil })
	stock = serviceStock{adapter: []string{os.Args[0], filepath.Join(dir, "missing.js")}}
	stock.update(ctx, db, lex, source, func() error { return nil })
	for _, lang := range []string{"en", "ja"} {
		calls, err := publication.DailyCallsForDay(ctx, db, lang, testDay(0).Format(time.DateOnly))
		if err != nil || calls != 0 {
			t.Fatalf("%s charged before adapter launch: %d, err=%v", lang, calls, err)
		}
	}
}

func TestToolFailureStopsBothLanguagesUntilNextDay(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lex := soakLexicon(t)
	at := testDay(0)
	calls := 0
	source := maintenanceSource(0, func(context.Context, string) (string, error) {
		calls++
		return "", acp.ErrToolFailed
	}, func() time.Time { return at })
	var stock serviceStock
	synced := func() error { return nil }
	stock.update(ctx, db, lex, source, synced)
	at = at.Add(time.Hour)
	stock.update(ctx, db, lex, source, synced)
	if calls != 1 {
		t.Fatalf("shared tool outage triggered %d calls", calls)
	}
	for lang, want := range map[string]int{"en": 1, "ja": 0} {
		n, err := publication.DailyCallsForDay(ctx, db, lang, testDay(0).Format(time.DateOnly))
		if err != nil || n != want {
			t.Fatalf("%s charged %d calls, want %d: %v", lang, n, want, err)
		}
	}
	at = testDay(1)
	stock.update(ctx, db, lex, source, synced)
	if calls != 2 {
		t.Fatalf("next day: %d calls", calls)
	}
}
