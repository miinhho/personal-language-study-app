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

func TestAssignmentsRotateBeforeReplacementAndStayExhausted(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	at := time.Date(2027, 1, 3, 12, 0, 0, 0, time.Local)
	var categories []string
	source := Publisher{DailyCalls: 20, Now: func() time.Time { return at }, Request: func(_ context.Context, prompt string) (string, error) {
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
	if err := source.Daily(ctx, db, lex, "en"); !errors.Is(err, ErrAssignmentsExhausted) {
		t.Fatal(err)
	}
	if n, err := publication.DailyQuota(ctx, db, "en", "2027-01-03"); err != nil || n != 3 || len(categories) != 6 {
		t.Fatal(n, categories, err)
	}
	if err := source.Daily(ctx, db, lex, "en"); !errors.Is(err, ErrAssignmentsExhausted) || len(categories) != 6 {
		t.Fatal(categories, err)
	}
	for i := range 3 {
		if categories[i] != categories[3+i] || categories[i] == categories[(i+1)%3] {
			t.Fatal("assignment queue skipped or repeated a category", categories)
		}
	}
	if n, err := learner.Unread(ctx, db, "en"); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}

func TestNoReviewOrChargeForYesterdayAfterMidnight(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	now := time.Date(2026, 2, 28, 23, 59, 0, 0, time.FixedZone("KST", 9*3600))
	s := Publisher{Now: func() time.Time { return now }, Request: func(_ context.Context, prompt string) (string, error) {
		now = now.Add(time.Minute)
		return writeLesson(t, prompt, 1), nil
	}}
	if err := s.Daily(ctx, db, lex, "en"); err != nil {
		t.Fatal(err)
	}
	if charged, err := publication.DailyCallsForDay(ctx, db, "en", "2026-02-28"); err != nil || charged != 1 {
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
		case 1, 3, 5:
			if strings.Contains(prompt, "wrong category") {
				t.Fatal("feedback leaked across slots")
			}
			return writeLesson(t, prompt, calls), nil
		case 2:
			return `{"decision":"reject","reason":"wrong category"}`, nil
		case 7, 8:
			if !strings.Contains(prompt, "wrong category") || !strings.Contains(prompt, "친구에게 도움을 부탁하는 상황") || strings.Contains(prompt, `"prior":`) {
				t.Fatal(prompt)
			}
			if calls == 7 {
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
	// A checkpoint approved before baseMeaning was introduced must still publish unchanged.
	if _, err := db.Exec(`UPDATE pending_reviews SET payload=json_remove(payload,'$.Draft.lines[0].uses[0].baseMeaning')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DROP TRIGGER fail_once"); err != nil {
		t.Fatal(err)
	}
	if err := source.Daily(ctx, db, lex, "en"); err != nil {
		t.Fatal(err)
	}
	var deliveries int
	if err := db.QueryRow("SELECT count(*) FROM outbox WHERE id=? AND json_type(payload,'$.lines[0].uses[0].baseMeaning') IS NULL", pending.ID).Scan(&deliveries); err != nil || deliveries != 1 || writes != 3 || reviews != 3 {
		t.Fatal(err, deliveries, writes, reviews)
	}
}

func TestProviderFailureCannotResetManuscriptLimitOnRestart(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	now := time.Date(2027, 1, 3, 9, 0, 0, 0, time.UTC)
	var writes, reviews int
	down := errors.New("provider unavailable")
	var first string
	request := func(_ context.Context, prompt string) (string, error) {
		if strings.HasPrefix(prompt, "Produce one") {
			writes++
			return writeLesson(t, prompt, writes), nil
		}
		reviews++
		if writes == 1 {
			if first != "" && first != prompt {
				t.Fatal("changed draft on review retry")
			}
			first = prompt
			return "", down
		}
		return approveLesson, nil
	}
	for pass := 1; pass <= 3; pass++ {
		publisher := Publisher{Request: request, Now: func() time.Time { return now }}
		err := publisher.Daily(ctx, db, lex, "en")
		if pass < 3 {
			if !errors.Is(err, ErrProvider) || !errors.Is(err, down) || writes != 1 || reviews != pass {
				t.Fatal(pass, writes, reviews, err)
			}
		} else if err != nil || writes != 4 || reviews != 5 {
			t.Fatal(writes, reviews, err)
		}
	}
	var sent int
	if err := db.QueryRow("SELECT count(*) FROM outbox").Scan(&sent); err != nil || sent != 3 {
		t.Fatal(sent, err)
	}
}

func TestUnmeteredLegacyDraftCannotBypassReservation(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	day := time.Date(2027, 1, 3, 9, 0, 0, 0, time.UTC)
	calls := 0
	publisher := Publisher{Now: func() time.Time { return day }, Request: func(_ context.Context, prompt string) (string, error) {
		calls++
		if calls == 1 {
			return writeLesson(t, prompt, 1), nil
		}
		return "", errors.New("outage")
	}}
	if err := publisher.Daily(ctx, db, lex, "en"); !errors.Is(err, ErrProvider) {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE pending_reviews SET payload=json_remove(payload,'$.Calls') WHERE lang='en'"); err != nil {
		t.Fatal(err)
	}
	if err := publisher.Daily(ctx, db, lex, "en"); err == nil || calls != 2 {
		t.Fatal("unmetered draft resumed", calls, err)
	}
}
