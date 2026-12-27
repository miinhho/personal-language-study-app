package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/acp"
	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
)

// The adapter launches the current executable for read-only dictionary tools.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "tools" {
		main()
		return
	}
	os.Exit(m.Run())
}

var liveWeek = flag.String("live-week", "", "opt in to 7 days of real Luna calls in this dedicated directory")
var resumeWeek = flag.String("resume-live-week", "", "continue the previously interrupted Luna week in this directory")

// Validate both paths before either language can spend model calls.
func weekDirectory(fresh, resume string) (string, error) {
	if resume != "" {
		if fresh != "" {
			return "", errors.New("choose either -live-week or -resume-live-week")
		}
		for _, lang := range []string{"en", "ja"} {
			info, err := os.Stat(filepath.Join(resume, lang, "week.sqlite"))
			if err != nil {
				return "", err
			}
			if !info.Mode().IsRegular() || info.Size() == 0 {
				return "", fmt.Errorf("missing %s week database", lang)
			}
		}
		return resume, nil
	}
	if err := os.MkdirAll(fresh, 0700); err != nil {
		return "", err
	}
	entries, err := os.ReadDir(fresh)
	if err != nil {
		return "", err
	}
	if len(entries) > 0 {
		return "", errors.New("-live-week requires an empty directory. Use -resume-live-week for the same interrupted run")
	}
	return fresh, nil
}

func TestLivePublicationWeek(t *testing.T) {
	if *liveWeek == "" && *resumeWeek == "" {
		t.Skip("explicit opt-in required")
	}
	lex := os.Getenv("STUDY_LIVE_LEXICON")
	adapter := os.Getenv("STUDY_LIVE_ADAPTER")
	if !filepath.IsAbs(lex) || !filepath.IsAbs(adapter) {
		t.Fatal("provide absolute STUDY_LIVE_LEXICON and STUDY_LIVE_ADAPTER paths")
	}
	root, err := weekDirectory(*liveWeek, *resumeWeek)
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"en", "ja"} {
		if *resumeWeek == "" {
			if err := os.Mkdir(filepath.Join(root, lang), 0700); err != nil {
				t.Fatal(err)
			}
		}
		db, err := database.Open(t.Context(), filepath.Join(root, lang, "week.sqlite"))
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
	for _, lang := range []string{"en", "ja"} {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(root, lang, "week.sqlite")
			for i := 0; i < 7; i++ {
				date := time.Date(2030, 1, 7+i, 12, 0, 0, 0, time.Local)
				if !t.Run(date.Format(time.DateOnly), func(t *testing.T) {
					runLiveDay(t, path, lex, adapter, lang, date)
				}) {
					return
				}
			}
		})
	}
}

func runLiveDay(t *testing.T, path, lex, adapter, lang string, date time.Time) {
	ctx := t.Context()
	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	day := date.Format(time.DateOnly)
	plan, err := publication.DailyPlan(ctx, db, lang, day)
	if err != nil {
		t.Fatal(err)
	}
	before, err := publication.DailyCallsForDay(ctx, db, lang, day)
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	// Skip generation for previous completed dates, but always verify the
	// stored decisions and outbox rows before accepting their results.
	if plan == nil || !plan.Closed {
		base, err := nextWeekTime(ctx, db, lang, date)
		if err != nil {
			t.Fatal(err)
		}
		clock := func() time.Time { return base.Add(time.Since(started)) }
		generate := acp.Adapter{Command: []string{"node", adapter}, Lexicon: lex}.Generate
		source := maintenanceSource(db, lang, 0, generate, clock)
		if err := dailyPass(ctx, db, lex, lang, source); err != nil {
			t.Fatal(err)
		}
		spent, err := publication.DailyCallsForDay(ctx, db, lang, day)
		if err != nil {
			t.Fatal(err)
		}
		source.Request = func(context.Context, string) (string, error) { t.Fatal("repeated generation"); return "", nil }
		if err := dailyPass(ctx, db, lex, lang, source); err != nil {
			t.Fatal(err)
		}
		if after, err := publication.DailyCallsForDay(ctx, db, lang, day); err != nil || after != spent {
			t.Fatalf("call budget changed %d -> %d: %v", spent, after, err)
		}
	}
	calls, err := verifyWeekDay(ctx, db, lang, date)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s %s published=3 totalCalls=%d newCalls=%d elapsed=%s", lang, day, calls, calls-before, time.Since(started))
}

func nextWeekTime(ctx context.Context, db *sql.DB, lang string, date time.Time) (time.Time, error) {
	// A draft may already have a later timestamp than the last publication.
	var last int64
	err := db.QueryRowContext(ctx, `SELECT coalesce(max(at),0) FROM (
        SELECT max(created_at) at FROM practices WHERE lang=?1
        UNION ALL SELECT json_extract(payload,'$.CreatedAt') FROM pending_reviews WHERE lang=?1
    )`, lang).Scan(&last)
	if err != nil {
		return time.Time{}, err
	}
	next := time.UnixMilli(max(date.UnixMilli(), last+1)).In(date.Location())
	if next.Format(time.DateOnly) != date.Format(time.DateOnly) {
		return time.Time{}, errors.New("unexpected date in live week database")
	}
	return next, nil
}

func verifyWeekDay(ctx context.Context, db *sql.DB, lang string, date time.Time) (int, error) {
	day := date.Format(time.DateOnly)
	plan, err := publication.DailyPlan(ctx, db, lang, day)
	if err != nil {
		return 0, err
	}
	if plan == nil || len(plan.Assignments) != 3 || plan.Published != 3 {
		return 0, fmt.Errorf("incomplete plan for %s", day)
	}
	calls, err := publication.DailyCallsForDay(ctx, db, lang, day)
	if err != nil {
		return 0, err
	}
	if calls < 9 {
		return 0, fmt.Errorf("only %d calls for %s", calls, day)
	}
	start := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, date.Location())
	var total, verified int
	err = db.QueryRowContext(ctx, `SELECT count(*),count(*) FILTER(WHERE
         o.id IS NOT NULL AND json_extract(o.payload,'$.id')=p.id
         AND EXISTS(SELECT 1 FROM generation_history h WHERE h.run_id=p.id AND h.lang=p.lang
             AND h.stage='reviewer' AND NOT h.truncated AND json_extract(h.payload,'$.decision')='approve')
         AND EXISTS(SELECT 1 FROM generation_history h WHERE h.run_id=p.id AND h.lang=p.lang
             AND h.stage='coherence' AND NOT h.truncated AND json_extract(h.payload,'$.decision')='approve')
        ) FROM practices p LEFT JOIN outbox o ON o.id=p.id
        WHERE p.lang=? AND p.created_at>=? AND p.created_at<?`, lang, start.UnixMilli(), start.AddDate(0, 0, 1).UnixMilli()).Scan(&total, &verified)
	if err != nil {
		return 0, err
	}
	if total != 3 || verified != 3 {
		return 0, fmt.Errorf("%s has %d publications, %d with both approvals and outbox", day, total, verified)
	}
	return calls, nil
}

func TestWeekEvidenceRequiresExplicitResumeAndBothApprovals(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	if _, err := weekDirectory(root, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := weekDirectory("", root); err == nil {
		t.Fatal("resumed an empty directory")
	}
	for _, lang := range []string{"en", "ja"} {
		db, err := database.Open(ctx, filepath.Join(root, lang, "week.sqlite"))
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := weekDirectory(root, ""); err == nil {
		t.Fatal("reused old results for a new week")
	}
	if _, err := weekDirectory("", root); err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(ctx, filepath.Join(root, "en", "week.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lex := soakLexicon(t)
	a := &serverAdapter{lang: "en"}
	day := testDay(0)
	later := day.Add(time.Hour)
	first := maintenanceSource(db, "en", 4, a.generate, func() time.Time { return later })
	if err := dailyPass(ctx, db, lex, "en", first); !errors.Is(err, errDailyCalls) {
		t.Fatal(err)
	}
	next, err := nextWeekTime(ctx, db, "en", day)
	if err != nil || !next.After(later) {
		t.Fatal(next, err)
	}
	resume := maintenanceSource(db, "en", 9, a.generate, func() time.Time { return next })
	if err := dailyPass(ctx, db, lex, "en", resume); err != nil {
		t.Fatal(err)
	}
	if calls, err := verifyWeekDay(ctx, db, "en", day); err != nil || calls != 9 {
		t.Fatal(calls, err)
	}
	if _, err := db.Exec("DELETE FROM generation_history WHERE stage='coherence'"); err != nil {
		t.Fatal(err)
	}
	if _, err := verifyWeekDay(ctx, db, "en", day); err == nil {
		t.Fatal("accepted missing transcript approvals")
	}
}
