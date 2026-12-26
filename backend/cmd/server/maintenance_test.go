package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func testDay(day int) time.Time         { return time.Date(2026, 1, 1+day, 12, 0, 0, 0, time.Local) }
func dayClock(day int) func() time.Time { return func() time.Time { return testDay(day) } }

func TestDailyFreezesPlanAndDoesNotBackfill(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lex := soakLexicon(t)
	a := &serverAdapter{lang: "en"}
	source := maintenanceSource(db, "en", 40, a.generate, dayClock(0))
	if err := dailyPass(ctx, db, lex, "en", source); err != nil {
		t.Fatal(err)
	}
	if n, err := database.Unread(ctx, db, "en"); err != nil || n != 3 {
		t.Fatalf("stock=%d %v", n, err)
	}
	if err := dailyPass(ctx, db, "missing.sqlite", "en", source); err != nil {
		t.Fatalf("completed day opened dictionary: %v", err)
	}
	if a.productions != 3 || a.reviews != 3 {
		t.Fatalf("repeated calls: %+v", a)
	}
	// Missing days never produce more than the new day's allotment.
	source = maintenanceSource(db, "en", 40, a.generate, dayClock(9))
	if err := dailyPass(ctx, db, lex, "en", source); err != nil {
		t.Fatal(err)
	}
	if n, err := database.Unread(ctx, db, "en"); err != nil || n != 6 {
		t.Fatalf("backfilled stock=%d %v", n, err)
	}
	if a.productions != 6 || a.reviews != 6 {
		t.Fatalf("unexpected calls: %+v", a)
	}
}

func TestDailySettingsTakeEffectNextDayAndFreezeCapacity(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	event := wire.Event{ID: "settings", Lang: "en", Kind: "generation", At: testDay(0).UnixMilli(), Day: testDay(0).Format(time.DateOnly), Generation: &wire.Generation{Daily: 3, UnreadLimit: 2}}
	raw, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.StoreEvent(ctx, db, event.ID, string(raw)); err != nil {
		t.Fatal(err)
	}
	a := &serverAdapter{lang: "en"}
	lex := soakLexicon(t)
	if err := dailyPass(ctx, db, lex, "en", maintenanceSource(db, "en", 40, a.generate, dayClock(0))); err != nil {
		t.Fatal(err)
	}
	if n, err := database.Unread(ctx, db, "en"); err != nil || n != 3 {
		t.Fatalf("same-day settings applied: %d %v", n, err)
	}
	if err := dailyPass(ctx, db, "missing.sqlite", "en", maintenanceSource(db, "en", 40, a.generate, dayClock(1))); err != nil {
		t.Fatal(err)
	}
	plan, err := database.DailyPlan(ctx, db, "en", testDay(1).Format(time.DateOnly))
	if err != nil || plan == nil || len(plan.Assignments) != 0 || plan.UnreadLimit != 2 {
		t.Fatalf("full shelf plan=%+v %v", plan, err)
	}
	// Reading after the day was frozen cannot expand the plan.
	for i := range 2 {
		var id string
		if err := db.QueryRow(`SELECT p.id FROM practices p WHERE p.lang='en' AND NOT EXISTS
			(SELECT 1 FROM events e WHERE e.practice=p.id AND e.kind='open') LIMIT 1`).Scan(&id); err != nil {
			t.Fatal(err)
		}
		at := testDay(1).Add(time.Duration(i) * time.Second).UnixMilli()
		opened := wire.Event{ID: fmt.Sprintf("open_%d", i), Lang: "en", Kind: "open", At: at, Day: testDay(1).Format(time.DateOnly),
			PracticeID: id, Progress: &wire.Progress{PracticeID: id, FirstAt: &at, LastAt: &at}}
		raw, err := json.Marshal(opened)
		if err != nil {
			t.Fatal(err)
		}
		if err := database.StoreEvent(ctx, db, opened.ID, string(raw)); err != nil {
			t.Fatal(err)
		}
	}
	if err := dailyPass(ctx, db, "missing.sqlite", "en", maintenanceSource(db, "en", 40, a.generate, dayClock(1))); err != nil {
		t.Fatal(err)
	}
	if err := dailyPass(ctx, db, lex, "en", maintenanceSource(db, "en", 40, a.generate, dayClock(2))); err != nil {
		t.Fatal(err)
	}
	if n, err := database.Unread(ctx, db, "en"); err != nil || n != 2 {
		t.Fatalf("next-day cap: %d %v", n, err)
	}
}

func TestDailyPauseDoesNotOpenDictionary(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	event := wire.Event{ID: "pause", Lang: "en", Kind: "generation", At: testDay(0).UnixMilli(), Day: testDay(0).Format(time.DateOnly), Generation: &wire.Generation{Daily: 0, UnreadLimit: 21}}
	raw, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.StoreEvent(ctx, db, event.ID, string(raw)); err != nil {
		t.Fatal(err)
	}
	source := maintenanceSource(db, "en", 40, func(context.Context, string) (string, error) { return "", errors.New("unexpected adapter call") }, dayClock(1))
	if err := dailyPass(ctx, db, "missing.sqlite", "en", source); err != nil {
		t.Fatal(err)
	}
	plan, err := database.DailyPlan(ctx, db, "en", testDay(1).Format(time.DateOnly))
	if err != nil || plan == nil || plan.Daily != 0 || len(plan.Assignments) != 0 {
		t.Fatalf("pause plan=%+v %v", plan, err)
	}
	var reported string
	if notice, err := takePartialPlan(ctx, db, "en", testDay(1).Format(time.DateOnly), &reported); err != nil || notice != nil {
		t.Fatalf("paused day produced warning: %+v %v", notice, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := maintainStock(canceled, db, "missing.sqlite", "en", 40, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled=%v", err)
	}
}

func TestPartialDayReportedOnceWithoutRetry(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "study.sqlite")
	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lex := soakLexicon(t)
	a := &serverAdapter{lang: "en"}
	rejections := 0
	generate := func(ctx context.Context, prompt string) (string, error) {
		raw, err := a.generate(ctx, prompt)
		if err == nil && strings.HasPrefix(prompt, "Review one") && rejections < 2 {
			rejections++
			return `{"listeners":[["친구"],["나"]],"quotedAudience":[],"categoryConflict":"","participants":["친구","나"],"literal":"확인을 부탁한다.","setup":"","dialogue":"대화 목적이 불분명합니다.","cards":"","replace":true}`, nil
		}
		return raw, err
	}
	source := maintenanceSource(db, "en", 40, generate, nil)
	if err := dailyPass(ctx, db, lex, "en", source); err != nil {
		t.Fatal(err)
	}
	day := time.Now().Format(time.DateOnly)
	status, err := dailyStatus(ctx, db, "en", day)
	if err != nil || !strings.Contains(status, "2/3 published, 1 shortfall") {
		t.Fatalf("status=%s %v", status, err)
	}
	var reported string
	plan, err := takePartialPlan(ctx, db, "en", day, &reported)
	if err != nil || plan == nil || plan.Published != 2 {
		t.Fatalf("first notice=%+v %v", plan, err)
	}
	before := a.productions + a.reviews
	if err := dailyPass(ctx, db, "missing.sqlite", "en", source); err != nil {
		t.Fatal(err)
	}
	plan, err = takePartialPlan(ctx, db, "en", day, &reported)
	if err != nil || plan != nil || a.productions+a.reviews != before {
		t.Fatalf("repeated completed plan: %+v %v", plan, err)
	}
	output, err := os.CreateTemp(t.TempDir(), "status-*.txt")
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = output
	runErr := run(ctx, []string{"-db", path, "-lexicon", "missing.sqlite", "-lang", "en", "-daily", "--", "unused-adapter"})
	os.Stdout = stdout
	if err := output.Close(); err != nil || runErr != nil {
		t.Fatalf("daily=%v close=%v", runErr, err)
	}
	data, err := os.ReadFile(output.Name())
	if err != nil || !strings.Contains(string(data), "2/3 published, 1 shortfall") {
		t.Fatalf("daily output=%s %v", data, err)
	}
}

func TestMaximumDailySettingsHaveSeparateLanguageBudgets(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lex := soakLexicon(t)
	for _, lang := range []string{"en", "ja"} {
		e := wire.Event{ID: "settings_" + lang, Lang: lang, Kind: "generation", At: testDay(0).UnixMilli(), Day: testDay(0).Format(time.DateOnly), Generation: &wire.Generation{Daily: 10, UnreadLimit: 100}}
		raw, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		if err := database.StoreEvent(ctx, db, e.ID, string(raw)); err != nil {
			t.Fatal(err)
		}
	}
	for _, lang := range []string{"en", "ja"} {
		a := &serverAdapter{lang: lang}
		if err := dailyPass(ctx, db, lex, lang, maintenanceSource(db, lang, 40, a.generate, dayClock(1))); err != nil {
			t.Fatal(err)
		}
		n, err := database.Unread(ctx, db, lang)
		if err != nil || n != 10 {
			t.Fatalf("%s stock=%d %v", lang, n, err)
		}
		calls, err := database.DailyCallsForDay(ctx, db, lang, testDay(1).Format(time.DateOnly))
		if err != nil || calls != 20 {
			t.Fatalf("%s calls=%d %v", lang, calls, err)
		}
	}
}

func TestDailyBalancesCategoriesAfterRecentExposure(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO situations VALUES(1,'업무','보고서 확인');
        INSERT INTO practices VALUES('old','en','보고서',1,1,'old');
        INSERT INTO events VALUES('open','{"kind":"open","lang":"en","practiceId":"old","at":1,"progress":{"line":0}}',1),
        ('grade','{"kind":"grade","lang":"en","wordId":"w","at":3,"rating":1,"memory":{"due":1}}',3);`); err != nil {
		t.Fatal(err)
	}
	var categories []string
	a := &serverAdapter{lang: "en"}
	source := maintenanceSource(db, "en", 40, func(ctx context.Context, prompt string) (string, error) {
		if strings.HasPrefix(prompt, "Produce one") {
			_, raw, _ := strings.Cut(prompt, "Production data: ")
			var data struct {
				Assignment struct {
					Category string `json:"category"`
				} `json:"assignment"`
			}
			if err := json.NewDecoder(strings.NewReader(raw)).Decode(&data); err != nil {
				return "", err
			}
			categories = append(categories, data.Assignment.Category)
		}
		return a.generate(ctx, prompt)
	}, dayClock(0))
	if err := dailyPass(ctx, db, soakLexicon(t), "en", source); err != nil {
		t.Fatal(err)
	}
	if len(categories) != 3 || categories[0] == "업무" || categories[0] == categories[1] || categories[1] == categories[2] || categories[0] == categories[2] {
		t.Fatalf("expected fresh, balanced categories: %v", categories)
	}
}

func TestDailyOptions(t *testing.T) {
	for _, args := range [][]string{
		{"-daily"}, {"-maintain"}, {"-daily", "-maintain", "--", "adapter"},
		{"-daily", "-daily-calls", "0", "--", "adapter"},
		{"-daily", "-daily-calls", "1", "--", "adapter"},
		{"-maintain", "-daily-calls", "201", "--", "adapter"},
		{"-check", "-daily-calls", "1"}, {"-target", "3", "--", "adapter"},
		{"-maintain", "-low", "1", "--", "adapter"}, {"-maintain", "-batch", "2", "--", "adapter"},
	} {
		if err := run(t.Context(), args); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}
