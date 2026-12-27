package generator

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/generator/plan"
	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
)

func dailyTestDB(t *testing.T) (*sql.DB, *sql.DB) {
	t.Helper()
	db, err := database.Open(t.Context(), filepath.Join(t.TempDir(), "daily.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db, lessontest.Lexicon(t)
}

func writeLesson(t *testing.T, prompt string, n int) string {
	t.Helper()
	_, raw, ok := strings.Cut(prompt, "Production data: ")
	if !ok {
		t.Fatal("unexpected request", prompt)
	}
	var in struct {
		Assignment plan.Assignment `json:"assignment"`
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		t.Fatal(err)
	}
	c := lessontest.Draft(in.Assignment.Category)
	c.Title = fmt.Sprintf("도움 요청 %d", n)
	c.Tags = []string{"약속", "도움"}
	c.Lines[1].Text = fmt.Sprintf("Sure, meet me at %d.", n)
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

const approveLesson = `{"decision":"approve"}`

func TestDayBoundaryNeverPublishesLateOrCatchesUp(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	day := time.Date(2026, 3, 1, 23, 59, 0, 0, time.FixedZone("KST", 9*3600))
	n := 0
	source := Publisher{Now: func() time.Time { return day }, Request: func(_ context.Context, prompt string) (string, error) {
		if strings.HasPrefix(prompt, "Produce one") {
			n++
			return writeLesson(t, prompt, n), nil
		}
		if n == 1 {
			day = day.AddDate(0, 0, 4)
		}
		return approveLesson, nil
	}}
	for _, want := range []int{0, 3, 3} {
		if err := source.Daily(ctx, db, lex, "en"); err != nil {
			t.Fatal(err)
		}
		if got, err := learner.Unread(ctx, db, "en"); err != nil || got != want {
			t.Fatal(got, err)
		}
	}
	if n != 4 {
		t.Fatal("reused stale draft or generated missed days", n)
	}
}

func TestExhaustedWorkRotatesAndRemainsAvailableAfterRestart(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	at := time.Date(2027, 1, 3, 12, 0, 0, 0, time.Local)
	var categories []string
	source := Publisher{Now: func() time.Time { return at }, Request: func(_ context.Context, prompt string) (string, error) {
		if strings.HasPrefix(prompt, "Produce one short dialogue") {
			draft := writeLesson(t, prompt, len(categories)+1)
			var c lesson.Draft
			if err := json.Unmarshal([]byte(draft), &c); err != nil {
				t.Fatal(err)
			}
			categories = append(categories, c.Category)
			return draft, nil
		}
		if len(categories) <= 6 {
			return `{"decision":"reject","reason":"wrong category"}`, nil
		}
		return approveLesson, nil
	}}
	if err := source.Daily(ctx, db, lex, "en"); err == nil || !strings.Contains(err.Error(), "daily plan incomplete") {
		t.Fatal(err)
	}
	if n, err := publication.DailyQuota(ctx, db, "en", "2027-01-03"); err != nil || n != 3 || len(categories) != 6 {
		t.Fatal(n, categories, err)
	}
	if err := source.Daily(ctx, db, lex, "en"); err != nil || len(categories) != 9 {
		t.Fatal(categories, err)
	}
	for i := range 3 {
		if categories[i*2] != categories[i*2+1] || categories[i*2] != categories[6+i] || categories[6+i] == categories[6+(i+1)%3] {
			t.Fatal("assignment queue skipped or repeated a category", categories)
		}
	}
	if n, err := learner.Unread(ctx, db, "en"); err != nil || n != 3 {
		t.Fatal(n, err)
	}
}

func TestNoReviewOrChargeForYesterdayAfterMidnight(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	now := time.Date(2026, 2, 28, 23, 59, 0, 0, time.FixedZone("KST", 9*3600))
	charged := 0
	s := Publisher{Now: func() time.Time { return now }, BeforeCall: func(_ context.Context, day string, _ int) error {
		charged++
		if day != "2026-02-28" {
			t.Fatalf("charged %s", day)
		}
		return nil
	}, Request: func(_ context.Context, prompt string) (string, error) {
		now = now.Add(time.Minute)
		return writeLesson(t, prompt, 1), nil
	}}
	if err := s.Daily(ctx, db, lex, "en"); err != nil || charged != 1 {
		t.Fatal(charged, err)
	}
}

func TestReplacementAvoidsRejectedPremiseAfterRestart(t *testing.T) {
	db, lex := dailyTestDB(t)
	calls := 0
	offline := errors.New("offline")
	source := Publisher{Request: func(_ context.Context, prompt string) (string, error) {
		calls++
		if strings.HasPrefix(prompt, "Produce") && !strings.Contains(prompt, `"catalog":[`) {
			t.Fatal("missing category context")
		}
		switch calls {
		case 1, 6, 8:
			if strings.Contains(prompt, "wrong category") {
				t.Fatal("feedback leaked across slots")
			}
			return writeLesson(t, prompt, calls), nil
		case 2:
			return `{"decision":"reject","reason":"wrong category"}`, nil
		case 3, 4:
			if !strings.Contains(prompt, "wrong category") || !strings.Contains(prompt, "친구에게 도움을 부탁하는 상황") || strings.Contains(prompt, `"prior":`) {
				t.Fatal(prompt)
			}
			if calls == 3 {
				return "", offline
			}
			return writeLesson(t, prompt, 4), nil
		default:
			return approveLesson, nil
		}
	}}
	if err := source.Daily(t.Context(), db, lex, "en"); !errors.Is(err, offline) {
		t.Fatal(err)
	}
	if err := source.Daily(t.Context(), db, lex, "en"); err != nil || calls != 9 {
		t.Fatal(calls, err)
	}
}

func TestApprovedDraftRetriesPublicationWithoutRepeatingReview(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	if _, err := db.Exec(`CREATE TRIGGER fail_once BEFORE INSERT ON outbox BEGIN SELECT RAISE(ABORT,'delivery blocked'); END`); err != nil {
		t.Fatal(err)
	}
	writes, reviews := 0, 0
	source := Publisher{Request: func(_ context.Context, prompt string) (string, error) {
		if strings.HasPrefix(prompt, "Review one") {
			reviews++
			return approveLesson, nil
		}
		writes++
		return writeLesson(t, prompt, writes), nil
	}}
	if err := source.Daily(ctx, db, lex, "en"); err == nil || !strings.Contains(err.Error(), "delivery blocked") {
		t.Fatal(err)
	}
	raw, err := publication.PendingReview(ctx, db, "en")
	var pending job
	if err != nil || json.Unmarshal([]byte(raw), &pending) != nil || !pending.Approved || pending.Draft == nil {
		t.Fatal(raw, err)
	}
	if _, err := db.Exec("DROP TRIGGER fail_once"); err != nil {
		t.Fatal(err)
	}
	if err := source.Daily(ctx, db, lex, "en"); err != nil {
		t.Fatal(err)
	}
	var deliveries int
	if err := db.QueryRow("SELECT count(*) FROM outbox WHERE id=?", pending.ID).Scan(&deliveries); err != nil || deliveries != 1 || writes != 3 || reviews != 3 {
		t.Fatal(err, deliveries, writes, reviews)
	}
}
