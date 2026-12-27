package main

import (
	"context"
	"flag"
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

func TestLivePublicationWeek(t *testing.T) {
	if *liveWeek == "" {
		t.Skip("explicit opt-in required")
	}
	lex := os.Getenv("STUDY_LIVE_LEXICON")
	adapter := os.Getenv("STUDY_LIVE_ADAPTER")
	if !filepath.IsAbs(lex) || !filepath.IsAbs(adapter) {
		t.Fatal("provide absolute STUDY_LIVE_LEXICON and STUDY_LIVE_ADAPTER paths")
	}
	for _, lang := range []string{"en", "ja"} {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()
			dir := filepath.Join(*liveWeek, lang)
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "week.sqlite")
			for i := 0; i < 7; i++ {
				date := time.Date(2030, 1, 7+i, 12, 0, 0, 0, time.Local)
				if !t.Run(date.Format(time.DateOnly), func(t *testing.T) {
					runLiveDay(t, path, lex, adapter, lang, date, 3*(i+1))
				}) {
					return
				}
			}
		})
	}
}

func runLiveDay(t *testing.T, path, lex, adapter, lang string, date time.Time, expected int) {
	ctx := t.Context()
	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	day := date.Format(time.DateOnly)
	// A restarted test must never move the planner's clock backwards.
	var latest string
	if err := db.QueryRowContext(ctx, "SELECT coalesce(max(day),'') FROM daily_plans WHERE lang=?", lang).Scan(&latest); err != nil {
		t.Fatal(err)
	}
	if latest > day {
		var published int
		if err := db.QueryRowContext(ctx, "SELECT published FROM daily_plans WHERE lang=? AND day=?", lang, day).Scan(&published); err != nil || published != 3 {
			t.Fatalf("previous day %s incomplete: published=%d err=%v", day, published, err)
		}
		return
	}
	start := time.Now()
	clock := func() time.Time { return date.Add(time.Since(start)) }
	generate := acp.Adapter{Command: []string{"node", adapter}, Lexicon: lex}.Generate
	source := maintenanceSource(db, lang, 0, generate, clock)
	if err := dailyPass(ctx, db, lex, lang, source); err != nil {
		t.Fatal(err)
	}
	plan, err := publication.DailyPlan(ctx, db, lang, day)
	if err != nil || plan == nil || len(plan.Assignments) != 3 || plan.Published != 3 {
		t.Fatalf("plan=%+v err=%v", plan, err)
	}
	calls, err := publication.DailyCallsForDay(ctx, db, lang, day)
	if err != nil || calls < 9 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
	t.Logf("%s %s published=3 calls=%d duration=%s", lang, day, calls, time.Since(start))
	source.Request = func(context.Context, string) (string, error) { t.Fatal("repeated generation"); return "", nil }
	if err := dailyPass(ctx, db, lex, lang, source); err != nil {
		t.Fatal(err)
	}
	if after, err := publication.DailyCallsForDay(ctx, db, lang, day); err != nil || after != calls {
		t.Fatalf("call budget changed %d -> %d: %v", calls, after, err)
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM outbox").Scan(&count); err != nil || count != expected {
		t.Fatalf("outbox=%d err=%v", count, err)
	}
}
