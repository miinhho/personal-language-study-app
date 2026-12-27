package database

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
)

func openDailyStore(t *testing.T) *sql.DB {
	t.Helper()
	db, err := Open(t.Context(), filepath.Join(t.TempDir(), "daily.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func policyEvent(t *testing.T, db *sql.DB, id, day string, at int64, daily, limit int) {
	t.Helper()
	raw := fmt.Sprintf(`{"kind":"generation","day":%q,"lang":"en","at":%d,"generation":{"daily":%d,"unreadLimit":%d}}`, day, at, daily, limit)
	if _, err := db.Exec("INSERT INTO events(id,payload,received_at) VALUES(?,?,1)", id, raw); err != nil {
		t.Fatal(err)
	}
}

func TestLaterPolicyWinsWhenTravelMovesLocalDateBack(t *testing.T) {
	ctx, db := t.Context(), openDailyStore(t)
	first := time.Date(2027, 1, 2, 0, 10, 0, 0, time.FixedZone("UTC+9", 9*3600))
	later := first.Add(30 * time.Minute).In(time.FixedZone("UTC+8", 8*3600))
	// The older setting was recorded on a later calendar date and synced last.
	policyEvent(t, db, "pause", later.Format(time.DateOnly), later.UnixMilli(), 0, 12)
	policyEvent(t, db, "resume", first.Format(time.DateOnly), first.UnixMilli(), 3, 21)
	if daily, limit, err := DailyPolicy(ctx, db, "en", "2027-01-03"); err != nil || daily != 0 || limit != 12 {
		t.Fatalf("expected the later pause, got daily=%d limit=%d err=%v", daily, limit, err)
	}
}

func TestDayPolicyAndPlanAreStableAcrossLateEventsAndRestart(t *testing.T) {
	ctx, db := t.Context(), openDailyStore(t)
	const day = "2027-01-03"
	if initial, err := DailyPlan(ctx, db, "en", day); err != nil || initial != nil {
		t.Fatal(initial, err)
	}
	policyEvent(t, db, "today", day, 9, 0, 100)
	if daily, limit, err := DailyPolicy(ctx, db, "en", day); err != nil || daily != 3 || limit != 21 {
		t.Fatal(daily, limit, err)
	}
	policyEvent(t, db, "z", "2027-01-02", 4, 10, 2)
	policyEvent(t, db, "a", "2027-01-02", 4, 1, 9)
	policyEvent(t, db, "zz", "2027-01-02", 3, 0, 1)
	policyEvent(t, db, "older", "2027-01-01", 2, 0, 1)
	if quota, err := DailyQuota(ctx, db, "en", day); err != nil || quota != 2 {
		t.Fatal(quota, err)
	}
	if quota, err := DailyQuota(ctx, db, "ja", day); err != nil || quota != 3 {
		t.Fatal(quota, err)
	}
	if err := AcquireGeneration(ctx, db, "en", "owner"); err != nil {
		t.Fatal(err)
	}
	if err := Save(ctx, db, reviewPractice("imported", "Let's go!")); err != nil {
		t.Fatal(err)
	}
	const first = `{"category":"일상","sense":"a&b"}`
	rows := []string{first, `{"category":"업무"}`}
	plan, err := StartDay(ctx, db, "en", day, "owner", rows)
	if err != nil || plan.Daily != 10 || plan.UnreadLimit != 2 || !slices.Equal(plan.Assignments, []string{first}) {
		t.Fatal(plan, err)
	}
	rows[0] = "changed"
	if plan.Assignments[0] != first {
		t.Fatal("plan aliases mutable input")
	}
	policyEvent(t, db, "late", "2027-01-02", 5, 0, 100)
	plan, err = StartDay(ctx, db, "en", day, "owner", nil)
	if err != nil || plan.Daily != 10 || !slices.Equal(plan.Assignments, []string{first}) {
		t.Fatal(plan, err)
	}
	if err := StageReview(ctx, db, "en", "owner", `{"day":"2027-01-03","slot":0}`); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	var main, source string
	var id int
	if err := db.QueryRow("PRAGMA database_list").Scan(&id, &main, &source); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "copy.sqlite")
	if err := Restore(ctx, source, path); err != nil {
		t.Fatal(err)
	}
	copyDB, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer copyDB.Close()
	if err := AcquireGeneration(ctx, copyDB, "en", "new"); err != nil {
		t.Fatal(err)
	}
	plan, err = DailyPlan(ctx, copyDB, "en", day)
	if err != nil || plan.Daily != 10 || !slices.Equal(plan.Assignments, []string{first}) {
		t.Fatal(plan, err)
	}
	if pending, err := PendingReview(ctx, copyDB, "en"); err != nil || pending == "" {
		t.Fatal(pending, err)
	}
	plan, err = StartDay(ctx, copyDB, "en", "2027-01-04", "new", rows)
	if err != nil || plan.Daily != 0 || len(plan.Assignments) != 0 {
		t.Fatal(plan, err)
	}
	if pending, err := PendingReview(ctx, copyDB, "en"); err != nil || pending != "" {
		t.Fatal(pending, err)
	}
	var archived int
	if err := copyDB.QueryRow("SELECT count(*) FROM archived_reviews WHERE lang='en'").Scan(&archived); err != nil || archived != 1 {
		t.Fatal(archived, err)
	}
	if back, err := StartDay(ctx, copyDB, "en", day, "new", rows); err != nil || back == nil || len(back.Assignments) > 0 {
		t.Fatal(back, err)
	}
}

func TestFinishSlotConsumesLeaseOnlyWithCompletePublication(t *testing.T) {
	ctx, db := t.Context(), openDailyStore(t)
	const day = "2027-01-03"
	const payload = `{"day":"2027-01-03","slot":0,"ID":"first"}`
	if err := AcquireGeneration(ctx, db, "en", "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := StartDay(ctx, db, "en", day, "a", []string{"{}", "{}"}); err == nil {
		t.Fatal("silently froze an undersized plan")
	}
	if _, err := StartDay(ctx, db, "en", day, "a", []string{"{}", "{}", "{}"}); err != nil {
		t.Fatal(err)
	}
	if err := StageReview(ctx, db, "en", "a", payload); err != nil {
		t.Fatal(err)
	}
	p := reviewPractice("first", "Here we go!")
	const scene = `{"practiceId":"first"}`
	wrong := reviewPractice("other", "We go!")
	if ok, err := FinishSlot(ctx, db, "en", day, "a", payload, 0, &wrong, `{"practiceId":"other"}`, ""); err == nil || ok {
		t.Fatal("wrong job accepted", err)
	}

	for _, bad := range []struct {
		owner, job, scene string
		slot              int
	}{
		{"wrong", payload, scene, 0},
		{"a", payload, scene, 1},
		{"a", payload, "{}", 0},
		{"a", `{"day":"2027-01-03","slot":0,"extra":1}`, scene, 0},
	} {
		if ok, err := FinishSlot(ctx, db, "en", day, bad.owner, bad.job, bad.slot, &p, bad.scene, ""); err == nil || ok {
			t.Fatal("accepted invalid completion", bad)
		}
	}
	if n, err := Unread(ctx, db, "en"); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if _, err := db.Exec("UPDATE refill_leases SET expires_at=1"); err != nil {
		t.Fatal(err)
	}
	if ok, err := FinishSlot(ctx, db, "en", day, "a", payload, 0, &p, scene, ""); err == nil || ok {
		t.Fatal(ok, err)
	}
	if err := AcquireGeneration(ctx, db, "en", "b"); err != nil {
		t.Fatal(err)
	}
	if ok, err := FinishSlot(ctx, db, "en", day, "b", payload, 0, &p, scene, ""); err != nil || !ok {
		t.Fatal(ok, err)
	}
	for _, query := range []string{"SELECT count(*) FROM practices", "SELECT count(*) FROM outbox", "SELECT count(*) FROM practice_tasks", "SELECT count(*) FROM generation_history WHERE stage='published_scene'"} {
		var n int
		if err := db.QueryRow(query).Scan(&n); err != nil || n != 1 {
			t.Fatal(query, n, err)
		}
	}
	const next = `{"day":"2027-01-03","slot":1}`
	for attempt := range 2 {
		if err := AcquireGeneration(ctx, db, "en", "c"); err != nil {
			t.Fatal(err)
		}
		if err := StageReview(ctx, db, "en", "c", next); err != nil {
			t.Fatal(err)
		}
		candidate := &p // duplicate speech consumes one attempt without publication
		if attempt == 1 {
			candidate = nil
		}
		if ok, err := FinishSlot(ctx, db, "en", day, "c", next, 1, candidate, scene, ""); err != nil || ok {
			t.Fatal(ok, err)
		}
		plan, err := DailyPlan(ctx, db, "en", day)
		if err != nil || plan.Published != 1 || plan.Failures != 1-attempt {
			t.Fatal(plan, err)
		}
	}
	if n, err := DailyQuota(ctx, db, "en", day); err != nil || n != 2 {
		t.Fatal(n, err)
	}
}

func TestDailyImportPausesExistingPlanWithoutConsumingIt(t *testing.T) {
	ctx, db := t.Context(), openDailyStore(t)
	const day = "2027-01-03"
	const payload = `{"day":"2027-01-03","slot":0}`
	policyEvent(t, db, "limit", "2027-01-02", 1, 3, 1)
	if _, err := StartDay(ctx, db, "en", day, "missing", nil); err == nil {
		t.Fatal("started without a lease")
	}
	if err := AcquireGeneration(ctx, db, "en", "owner"); err != nil {
		t.Fatal(err)
	}
	if _, err := StartDay(ctx, db, "en", day, "owner", []string{"bad"}); err == nil {
		t.Fatal("accepted invalid assignment")
	}
	if _, err := StartDay(ctx, db, "en", day, "owner", []string{"{}", "{}"}); err != nil {
		t.Fatal(err)
	}
	if err := StageReview(ctx, db, "en", "owner", payload); err != nil {
		t.Fatal(err)
	}
	if err := Save(ctx, db, reviewPractice("imported", "Let's hurry.")); err != nil {
		t.Fatal(err)
	}
	candidate := reviewPractice("second", "Not now.")
	if ok, err := FinishSlot(ctx, db, "en", day, "owner", payload, 0, &candidate, `{"practiceId":"second"}`, ""); err == nil || ok {
		t.Fatal(ok, err)
	}
	if got, err := PendingReview(ctx, db, "en"); err != nil || got != payload {
		t.Fatal("import discarded the draft", got, err)
	}
	if n, err := DailyQuota(ctx, db, "en", day); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if _, err := db.Exec(`INSERT INTO events(id,payload,received_at) VALUES('opened','{"kind":"open","lang":"en","practiceId":"imported","at":1}',1)`); err != nil {
		t.Fatal(err)
	}
	if n, err := Unread(ctx, db, "en"); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if n, err := DailyQuota(ctx, db, "en", day); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if ok, err := FinishSlot(ctx, db, "en", day, "owner", payload, 0, &candidate, `{"practiceId":"second"}`, ""); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if n, err := DailyQuota(ctx, db, "en", day); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}

func TestPublicationMigrationPreservesDraftAndRecoversSkippedWork(t *testing.T) {
	ctx, db := t.Context(), openDailyStore(t)
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, migrations)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 13); err != nil {
		t.Fatal(err)
	}
	p := reviewPractice("second", "Let's go!")
	p.CreatedAt = time.Date(2027, 1, 3, 12, 0, 0, 0, time.Local).UnixMilli()
	if err := Save(ctx, db, p); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO practice_tasks(practice,payload) VALUES('second','{}');
        INSERT INTO daily_plans(lang,day,daily,unread_limit,assignments,slot,published,failures)
        VALUES('en','2027-01-03',3,10,json_array('{"category":"A"}','{"category":"여행·이동"}','{"category":"B"}'),2,1,1),
              ('ja','2027-01-03',1,10,json_array('{"category":"C"}'),1,0,0);
        INSERT INTO pending_reviews VALUES('en','{"day":"2027-01-03","slot":2,"ID":"pending"}')`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	plan, err := DailyPlan(ctx, db, "en", "2027-01-03")
	want := []string{`{"category":"여행·이동"}`, `{"category":"B"}`, `{"category":"A"}`}
	if err != nil || plan.Published != 1 || plan.Failures != 1 || !slices.Equal(plan.Assignments, want) {
		t.Fatal(plan, err)
	}
	if got, err := PendingReview(ctx, db, "en"); err != nil || got != `{"day":"2027-01-03","slot":1,"ID":"pending"}` {
		t.Fatal(got, err)
	}
	if n, err := DailyQuota(ctx, db, "ja", "2027-01-03"); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}

func TestPublicationMigrationMatchesEachPublishedPracticeOnlyOnce(t *testing.T) {
	ctx, db := t.Context(), openDailyStore(t)
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, migrations)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 13); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2027, 1, 3, 12, 0, 0, 0, time.Local)
	for i, category := range []string{"A", "B", "A", "A"} {
		p := reviewPractice(fmt.Sprintf("p%d", i), fmt.Sprintf("See you at %d.", i+1))
		p.Category = category
		p.CreatedAt = day.UnixMilli()
		if i == 3 {
			p.CreatedAt = day.AddDate(0, 0, -1).UnixMilli()
		}
		if err := Save(ctx, db, p); err != nil {
			t.Fatal(err)
		}
	}
	// p2 was imported, and p3 was published yesterday. Only p0 and p1 count.
	if _, err := db.Exec(`INSERT INTO practice_tasks(practice,payload) VALUES('p0','{}'),('p1','{}'),('p3','{}');
        INSERT INTO daily_plans(lang,day,daily,unread_limit,assignments,slot,published)
        VALUES('en','2027-01-03',4,10,json_array('{"category":"A","n":1}','{"category":"A","n":2}','{"category":"B"}','{"category":"C"}'),4,2)`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	plan, err := DailyPlan(ctx, db, "en", "2027-01-03")
	want := []string{`{"category":"A","n":1}`, `{"category":"B"}`, `{"category":"A","n":2}`, `{"category":"C"}`}
	if err != nil || plan.Published != 2 || !slices.Equal(plan.Assignments, want) {
		t.Fatal(plan, err)
	}
}

func TestCheckpointRenewsOnlyCurrentLiveOwner(t *testing.T) {
	ctx, db := t.Context(), openDailyStore(t)
	if err := AcquireGeneration(ctx, db, "ja", "worker"); err != nil {
		t.Fatal(err)
	}
	set := func(expiry int64) {
		t.Helper()
		if _, err := db.Exec("UPDATE refill_leases SET expires_at=? WHERE lang='ja'", expiry); err != nil {
			t.Fatal(err)
		}
	}
	expires := func() int64 {
		t.Helper()
		var n int64
		if err := db.QueryRow("SELECT expires_at FROM refill_leases WHERE lang='ja'").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	near := time.Now().Add(time.Minute).UnixMilli()
	set(near)
	if err := StageReview(ctx, db, "ja", "other", "{}"); err == nil || expires() != near {
		t.Fatal("wrong owner renewed lease")
	}
	if err := StageReview(ctx, db, "ja", "worker", "{}"); err != nil || expires() <= near {
		t.Fatal("checkpoint failed to renew", err)
	}
	set(near)
	if err := ReplaceReview(ctx, db, "ja", "worker", "[]", "{}"); err == nil || expires() != near {
		t.Fatal("stale payload renewed lease")
	}
	set(1)
	if err := ReplaceReview(ctx, db, "ja", "worker", "{}", "[]"); err == nil || expires() != 1 {
		t.Fatal("expired lease resurrected")
	}
}
