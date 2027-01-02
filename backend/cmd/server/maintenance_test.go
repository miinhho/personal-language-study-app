package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
	"github.com/miinhho/personal-language-study-app/backend/internal/generator"
	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
	"github.com/miinhho/personal-language-study-app/backend/internal/metrics"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func testDay(day int) time.Time         { return time.Date(2026, 1, 1+day, 12, 0, 0, 0, time.Local) }
func dayClock(day int) func() time.Time { return func() time.Time { return testDay(day) } }

func dailyPass(ctx context.Context, db *sql.DB, lexicon, lang string, source generator.Publisher) error {
	_, err := runDaily(ctx, db, lexicon, lang, source)
	return err
}

func TestClockRollbackReportsClosedDayWithoutRepublishing(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &serverAdapter{lang: "en"}
	lex := soakLexicon(t)
	first := maintenanceSource(4, a.generate, dayClock(0))
	if err := dailyPass(ctx, db, lex, "en", first); !errors.Is(err, publication.ErrDailyCalls) {
		t.Fatal(err)
	}
	// Skip day 1 and leave day 2 with its own pending review.
	a.failReview = true
	next := maintenanceSource(2, a.generate, dayClock(2))
	if err := dailyPass(ctx, db, lex, "en", next); !errors.Is(err, errReviewFailure) {
		t.Fatal(err)
	}
	pending, err := publication.PendingReview(ctx, db, "en")
	if err != nil || pending == "" {
		t.Fatal(pending, err)
	}
	const progress = "2/3 published, 1 remaining, ACP calls=4 (closed)"
	status, err := dailyStatus(ctx, db, "en", testDay(0).Format(time.DateOnly), 0)
	if err != nil || !strings.Contains(status, progress) {
		t.Fatal(status, err)
	}
	retry := maintenanceSource(0, a.generate, dayClock(0))
	if err := dailyPass(ctx, db, "missing.sqlite", "en", retry); !errors.Is(err, errIncomplete) || !strings.Contains(err.Error(), progress) {
		t.Fatalf("closed plan should still report its shortfall: %v", err)
	}
	// Even a caller bypassing the command's quota preflight cannot reopen it.
	if err := retry.Daily(ctx, db, nil, "en"); err != nil {
		t.Fatal(err)
	}
	status, err = dailyStatus(ctx, db, "en", testDay(1).Format(time.DateOnly), 0)
	if err != nil || !strings.Contains(status, "closed without a plan") {
		t.Fatal(status, err)
	}
	if got, err := publication.PendingReview(ctx, db, "en"); err != nil || got != pending {
		t.Fatal("rollback disturbed later work", got, err)
	}
	if a.productions != 3 || a.reviews != 3 {
		t.Fatalf("rollback invoked the adapter: %+v", a)
	}
}

func TestMidnightBetweenQuotaAndGenerationDoesNotStartTomorrow(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	instant := testDay(0)
	clock := func() time.Time {
		at := instant
		instant = testDay(1)
		return at
	}
	a := &serverAdapter{lang: "en"}
	source := maintenanceSource(0, a.generate, clock)
	lex := soakLexicon(t)
	day, err := runDaily(ctx, db, lex, "en", source)
	if err == nil || day != testDay(0).Format(time.DateOnly) {
		t.Fatalf("unexpected success or shifted day: %s %v", day, err)
	}
	for _, d := range []int{0, 1} {
		date := testDay(d).Format(time.DateOnly)
		if plan, err := publication.DailyPlan(ctx, db, "en", date); err != nil || plan != nil {
			t.Fatalf("unexpected plan %s: %+v %v", date, plan, err)
		}
		if calls, err := publication.DailyCallsForDay(ctx, db, "en", date); err != nil || calls != 0 {
			t.Fatalf("unexpected calls %s: %d %v", date, calls, err)
		}
	}
	if a.productions != 0 || a.reviews != 0 {
		t.Fatalf("adapter invoked across date change: %+v", a)
	}
	day, err = runDaily(ctx, db, lex, "en", source)
	if err != nil || day != testDay(1).Format(time.DateOnly) || a.productions != 3 || a.reviews != 3 {
		t.Fatalf("next pass did not publish exactly today's target: %s %+v %v", day, a, err)
	}
}

func TestDailyFreezesPlanAndDoesNotBackfill(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lex := soakLexicon(t)
	a := &serverAdapter{lang: "en"}
	source := maintenanceSource(0, a.generate, dayClock(0))
	if err := dailyPass(ctx, db, lex, "en", source); err != nil {
		t.Fatal(err)
	}
	if n, err := learner.Unread(ctx, db, "en"); err != nil || n != 3 {
		t.Fatalf("stock=%d %v", n, err)
	}
	if err := dailyPass(ctx, db, "missing.sqlite", "en", source); err != nil {
		t.Fatalf("completed day opened dictionary: %v", err)
	}
	if a.productions != 3 || a.reviews != 3 {
		t.Fatalf("repeated calls: %+v", a)
	}
	// Missing days never produce more than the new day's allotment.
	source = maintenanceSource(0, a.generate, dayClock(9))
	if err := dailyPass(ctx, db, lex, "en", source); err != nil {
		t.Fatal(err)
	}
	if n, err := learner.Unread(ctx, db, "en"); err != nil || n != 6 {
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
	if err := delivery.StoreEvent(ctx, db, event.ID, string(raw)); err != nil {
		t.Fatal(err)
	}
	a := &serverAdapter{lang: "en"}
	lex := soakLexicon(t)
	if err := dailyPass(ctx, db, lex, "en", maintenanceSource(0, a.generate, dayClock(0))); err != nil {
		t.Fatal(err)
	}
	if n, err := learner.Unread(ctx, db, "en"); err != nil || n != 3 {
		t.Fatalf("same-day settings applied: %d %v", n, err)
	}
	if err := dailyPass(ctx, db, "missing.sqlite", "en", maintenanceSource(0, a.generate, dayClock(1))); err != nil {
		t.Fatal(err)
	}
	plan, err := publication.DailyPlan(ctx, db, "en", testDay(1).Format(time.DateOnly))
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
		if err := delivery.StoreEvent(ctx, db, opened.ID, string(raw)); err != nil {
			t.Fatal(err)
		}
	}
	if err := dailyPass(ctx, db, "missing.sqlite", "en", maintenanceSource(0, a.generate, dayClock(1))); err != nil {
		t.Fatal(err)
	}
	if err := dailyPass(ctx, db, lex, "en", maintenanceSource(0, a.generate, dayClock(2))); err != nil {
		t.Fatal(err)
	}
	if n, err := learner.Unread(ctx, db, "en"); err != nil || n != 2 {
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
	if err := delivery.StoreEvent(ctx, db, event.ID, string(raw)); err != nil {
		t.Fatal(err)
	}
	source := maintenanceSource(0, func(context.Context, string) (string, error) { return "", errors.New("unexpected adapter call") }, dayClock(1))
	if err := dailyPass(ctx, db, "missing.sqlite", "en", source); err != nil {
		t.Fatal(err)
	}
	plan, err := publication.DailyPlan(ctx, db, "en", testDay(1).Format(time.DateOnly))
	if err != nil || plan == nil || plan.Daily != 0 || len(plan.Assignments) != 0 {
		t.Fatalf("pause plan=%+v %v", plan, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := maintainStock(canceled, db, "missing.sqlite", "en", 0, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled=%v", err)
	}
}

func firstRejected(a *serverAdapter, n int) func(context.Context, string) (string, error) {
	return func(ctx context.Context, prompt string) (string, error) {
		raw, err := a.generate(ctx, prompt)
		if err == nil && strings.HasPrefix(prompt, "Review one") && a.reviews <= n {
			return rejected, nil
		}
		return raw, err
	}
}

func TestRejectedDraftsDoNotCountAndDailyCommandFailsUntilPublished(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "study.sqlite")
	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lex := soakLexicon(t)
	a := &serverAdapter{lang: "en"}
	generate := firstRejected(a, 2)
	day := time.Now().Format(time.DateOnly)
	if err := dailyPass(ctx, db, lex, "en", maintenanceSource(7, generate, nil)); !errors.Is(err, publication.ErrDailyCalls) {
		t.Fatalf("expected exhausted budget: %v", err)
	}
	args := []string{"-db", path, "-lexicon", lex, "-lang", "en", "-daily", "-daily-calls", "7", "--", "unused-adapter"}
	if err := run(ctx, args); !errors.Is(err, publication.ErrDailyCalls) || !strings.Contains(err.Error(), "1/3 published, 2 remaining, ACP calls=6, invocation limit=7") {
		t.Fatalf("partial plan reported success or lost progress: %v", err)
	}
	if err := dailyPass(ctx, db, lex, "en", maintenanceSource(10, generate, nil)); err != nil {
		t.Fatal(err)
	}
	if a.productions != 5 || a.reviews != 5 {
		t.Fatalf("already published work repeated: %+v", a)
	}
	if err := run(ctx, args); err != nil {
		t.Fatal(err)
	}
	status, err := dailyStatus(ctx, db, "en", day, 0)
	if err != nil || !strings.Contains(status, "3/3 published, 0 remaining, ACP calls=10, default limit=9") {
		t.Fatalf("status=%s %v", status, err)
	}
}

func TestPersistentRejectionsStopAtDefaultBudget(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &serverAdapter{lang: "ja"}
	source := maintenanceSource(0, firstRejected(a, 100), dayClock(0))
	lex := soakLexicon(t)
	for range 2 {
		if err := dailyPass(ctx, db, lex, "ja", source); !errors.Is(err, publication.ErrDailyCalls) || !strings.Contains(err.Error(), "0/3 published") {
			t.Fatalf("expected no publication and bounded retries: %v", err)
		}
	}
	if a.productions != 4 || a.reviews != 4 {
		t.Fatalf("daily budget bypassed: %+v", a)
	}
}

type metricsTransport struct {
	spans     int
	outcomes  []string
	published []int
}

func (m *metricsTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	defer req.Body.Close()
	var body struct {
		Batch []struct {
			Event      string
			Properties struct {
				Published int
				Outcome   string
			}
		}
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		return nil, err
	}
	for _, e := range body.Batch {
		switch e.Event {
		case "$ai_span":
			m.spans++
		case "$ai_trace":
			m.outcomes = append(m.outcomes, e.Properties.Outcome)
		case "practice_generation_day":
			m.published = append(m.published, e.Properties.Published)
		}
	}
	return nil, errors.New("offline")
}

func TestLastReviewedLessonCanPublishAfterBudgetExhaustion(t *testing.T) {
	transport := new(metricsTransport)
	ctx, flush := metrics.WithClient(t.Context(), "phc_test", &http.Client{Transport: transport})
	defer func() {
		flush()
		if transport.spans != 8 || strings.Join(transport.outcomes, ",") != "rejected,published,published,interrupted,published" || fmt.Sprint(transport.published) != "[2 3]" {
			t.Errorf("unexpected generation metrics: %+v", transport)
		}
	}()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// The replacement consumes the spare pair. Fail delivery of the last lesson
	// after review but before the practice and plan progress can commit.
	if _, err := db.Exec(`CREATE TRIGGER block_last BEFORE INSERT ON outbox
        WHEN (SELECT count(*) FROM outbox)=2 BEGIN SELECT RAISE(ABORT,'outbox blocked'); END`); err != nil {
		t.Fatal(err)
	}
	a := &serverAdapter{lang: "en"}
	lex := soakLexicon(t)
	source := maintenanceSource(8, firstRejected(a, 1), dayClock(0))
	if err := dailyPass(ctx, db, lex, "en", source); err == nil || !strings.Contains(err.Error(), "outbox blocked") || !strings.Contains(err.Error(), "2/3 published, 1 remaining, ACP calls=8") {
		t.Fatalf("expected delivery failure at the daily call limit: %v", err)
	}
	if _, err := db.Exec("DROP TRIGGER block_last"); err != nil {
		t.Fatal(err)
	}
	restarted := maintenanceSource(8, a.generate, dayClock(0))
	if err := dailyPass(ctx, db, lex, "en", restarted); err != nil {
		t.Fatal(err)
	}
	var deliveries int
	if err := db.QueryRow("SELECT count(*) FROM outbox").Scan(&deliveries); err != nil || deliveries != 3 || a.productions != 4 || a.reviews != 4 {
		t.Fatalf("deliveries=%d adapter=%+v err=%v", deliveries, a, err)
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
		if err := delivery.StoreEvent(ctx, db, e.ID, string(raw)); err != nil {
			t.Fatal(err)
		}
	}
	for _, lang := range []string{"en", "ja"} {
		a := &serverAdapter{lang: lang}
		if err := dailyPass(ctx, db, lex, lang, maintenanceSource(0, firstRejected(a, 5), dayClock(1))); err != nil {
			t.Fatal(err)
		}
		n, err := learner.Unread(ctx, db, lang)
		if err != nil || n != 10 {
			t.Fatalf("%s stock=%d %v", lang, n, err)
		}
		calls, err := publication.DailyCallsForDay(ctx, db, lang, testDay(1).Format(time.DateOnly))
		if err != nil || calls != 30 {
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
	source := maintenanceSource(0, func(ctx context.Context, prompt string) (string, error) {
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

func TestMalformedReviewsPreserveDraftWithinDefaultDailyBudget(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lex := soakLexicon(t)
	a := &serverAdapter{lang: "en"}
	generate := func(ctx context.Context, prompt string) (string, error) {
		raw, err := a.generate(ctx, prompt)
		if strings.HasPrefix(prompt, "Review one") && (a.reviews == 1 || a.reviews == 3) {
			return `{"decision":"approve","unresolved":true}`, nil
		}
		return raw, err
	}
	if err := dailyPass(ctx, db, lex, "en", maintenanceSource(0, generate, dayClock(0))); err != nil {
		t.Fatal(err)
	}
	var sent int
	if err := db.QueryRow("SELECT count(DISTINCT id) FROM outbox").Scan(&sent); err != nil || sent != 3 || a.productions != 3 || a.reviews != 5 {
		t.Fatal(sent, a.productions, a.reviews, err)
	}
}

// Invalid responses for the first draft must not consume the other lessons'
// calls. Neither the discarded manuscript nor its failed reports may publish.
func TestInvalidReviewsYieldToOtherAssignments(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &serverAdapter{lang: "en"}
	generate := func(ctx context.Context, prompt string) (string, error) {
		raw, err := a.generate(ctx, prompt)
		if err == nil && strings.HasPrefix(prompt, "Review one") && a.productions == 1 {
			return `{"decision":"approve","unresolved":true}`, nil
		}
		return raw, err
	}
	if err := dailyPass(ctx, db, soakLexicon(t), "en", maintenanceSource(0, generate, dayClock(0))); err != nil {
		t.Fatal(err)
	}
	var sent, invalid, leaked int
	err = db.QueryRow(`SELECT (SELECT count(*) FROM outbox),count(*),count(o.id)
 FROM generation_history h LEFT JOIN outbox o ON o.id=h.run_id
 WHERE h.stage='reviewer' AND json_type(h.payload,'$.invalidResponse') IS NOT NULL`).Scan(&sent, &invalid, &leaked)
	if err != nil || sent != 3 || invalid != 2 || leaked != 0 || a.productions != 4 || a.reviews != 5 {
		t.Fatalf("delivered=%d invalid=%d published invalid=%d adapter=%+v err=%v", sent, invalid, leaked, a, err)
	}
}

func TestHigherDailyLimitCannotReviveExhaustedAssignments(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lex := soakLexicon(t)
	a := &serverAdapter{lang: "ja"}
	for _, limit := range []int{20, 200} {
		err := dailyPass(ctx, db, lex, "ja", maintenanceSource(limit, firstRejected(a, 100), dayClock(0)))
		if !errors.Is(err, generator.ErrAssignmentsExhausted) || !strings.Contains(err.Error(), "0/3 published") || a.productions != 6 || a.reviews != 6 {
			t.Fatalf("limit=%d adapter=%+v err=%v", limit, a, err)
		}
	}
}

func TestMaintenanceDefersOnlyTheAffectedDay(t *testing.T) {
	var schedule maintenanceSchedule
	now := testDay(0)
	day := now.Format(time.DateOnly)
	provider := fmt.Errorf("review: %w", generator.ErrProvider)
	for _, minutes := range []int{30, 60, 120, 120} {
		if got := schedule.after(day, provider, now); got != time.Duration(minutes)*time.Minute {
			t.Fatal(minutes, got)
		}
	}
	if got := schedule.after(day, nil, now); got != maintenanceInterval {
		t.Fatal(got)
	}
	if got := schedule.after(day, provider, now); got != 30*time.Minute {
		t.Fatal("success did not reset backoff", got)
	}
	nearMidnight := now.Add(11*time.Hour + 59*time.Minute)
	if got := schedule.after(day, provider, nearMidnight); got != time.Minute {
		t.Fatal("blocked next day", got)
	}
	tomorrow := testDay(1)
	if got := schedule.after(tomorrow.Format(time.DateOnly), provider, tomorrow); got != 30*time.Minute {
		t.Fatal(got)
	}
	for _, reason := range []error{generator.ErrAssignmentsExhausted, publication.ErrDailyCalls, publication.ErrDeferred} {
		var paused maintenanceSchedule
		paused.after(day, fmt.Errorf("incomplete: %w", reason), now)
		if paused.exhaustedDay != day {
			t.Fatalf("unexpected retry after %v", reason)
		}
	}
}
