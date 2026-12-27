package database

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
)

func TestPublicationMigrationPreservesDraftAndRecoversSkippedWork(t *testing.T) {
	ctx := t.Context()
	db := legacyStore(t, filepath.Join(t.TempDir(), "study.sqlite"), 13)
	p := migrationPractice("second", "Let's go!")
	p.CreatedAt = time.Date(2027, 1, 3, 12, 0, 0, 0, time.Local).UnixMilli()
	if err := publication.Save(ctx, db, p); err != nil {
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
	plan, err := publication.DailyPlan(ctx, db, "en", "2027-01-03")
	want := []string{`{"category":"여행·이동"}`, `{"category":"B"}`, `{"category":"A"}`}
	if err != nil || plan.Published != 1 || plan.Failures != 1 || !slices.Equal(plan.Assignments, want) {
		t.Fatal(plan, err)
	}
	if got, err := publication.PendingReview(ctx, db, "en"); err != nil || got != `{"day":"2027-01-03","slot":1,"ID":"pending"}` {
		t.Fatal(got, err)
	}
	if n, err := publication.DailyQuota(ctx, db, "ja", "2027-01-03"); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}

func TestPublicationMigrationMatchesEachPublishedPracticeOnlyOnce(t *testing.T) {
	ctx := t.Context()
	db := legacyStore(t, filepath.Join(t.TempDir(), "study.sqlite"), 13)
	day := time.Date(2027, 1, 3, 12, 0, 0, 0, time.Local)
	for i, category := range []string{"A", "B", "A", "A"} {
		p := migrationPractice(fmt.Sprintf("p%d", i), fmt.Sprintf("See you at %d.", i+1))
		p.Category = category
		p.CreatedAt = day.UnixMilli()
		if i == 3 {
			p.CreatedAt = day.AddDate(0, 0, -1).UnixMilli()
		}
		if err := publication.Save(ctx, db, p); err != nil {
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
	plan, err := publication.DailyPlan(ctx, db, "en", "2027-01-03")
	want := []string{`{"category":"A","n":1}`, `{"category":"B"}`, `{"category":"A","n":2}`, `{"category":"C"}`}
	if err != nil || plan.Published != 2 || !slices.Equal(plan.Assignments, want) {
		t.Fatal(plan, err)
	}
}
