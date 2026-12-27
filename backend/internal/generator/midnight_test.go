package generator

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mattn/go-sqlite3"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
)

func TestNoModelRequestWhenBudgetReservationCrossesMidnight(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	now := time.Date(2027, 1, 1, 23, 59, 59, 0, time.FixedZone("KST", 9*3600))
	calls := 0
	source := Publisher{
		Now: func() time.Time { return now },
		BeforeCall: func(ctx context.Context, day string) error {
			ok, err := publication.ClaimDailyCallForDay(ctx, db, "en", day, 3)
			if !ok || err != nil {
				t.Fatal(ok, err)
			}
			now = now.Add(time.Second)
			return nil
		},
		Request: func(_ context.Context, prompt string) (string, error) {
			calls++
			return writeLesson(t, prompt, 1), nil
		},
	}
	if err := source.Daily(ctx, db, lex, "en"); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("%d requests started for yesterday after midnight", calls)
	}
	for day, want := range map[string]int{"2027-01-01": 1, "2027-01-02": 0} {
		if got, err := publication.DailyCallsForDay(ctx, db, "en", day); err != nil || got != want {
			t.Fatalf("%s: %d reservations, want %d: %v", day, got, want, err)
		}
	}
}

func TestMidnightDuringPublicationRollsBackOutboxAndProgress(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	before := time.Date(2027, 1, 1, 23, 59, 59, 0, time.FixedZone("KST", 9*3600))
	var crossed atomic.Bool
	// Advance local time only once the real SQLite transaction has written
	// the delivery. An earlier check outside the transaction cannot catch it.
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	err = conn.Raw(func(raw any) error {
		raw.(*sqlite3.SQLiteConn).RegisterUpdateHook(func(op int, _, table string, _ int64) {
			if op == sqlite3.SQLITE_INSERT && table == "outbox" {
				crossed.Store(true)
			}
		})
		return nil
	})
	if closeErr := conn.Close(); closeErr != nil || err != nil {
		t.Fatal(err, closeErr)
	}
	source := Publisher{
		Now: func() time.Time {
			if crossed.Load() {
				return before.Add(time.Second)
			}
			return before
		},
		Request: func(_ context.Context, prompt string) (string, error) {
			switch {
			case strings.HasPrefix(prompt, "Produce one short"):
				return writeLesson(t, prompt, 1), nil
			case strings.HasPrefix(prompt, "You are a critical native dialogue editor"):
				return `{"question":"도움 요청","answer":"Sure, meet me at 1.","gap":""}`, nil
			default:
				return approveLesson, nil
			}
		},
	}
	if err := source.Daily(ctx, db, lex, "en"); err != nil || !crossed.Load() {
		t.Fatal("did not reach delivery", err)
	}
	var lessons, deliveries, scenes, published, pending int
	err = db.QueryRow(`SELECT (SELECT count(*) FROM practices), (SELECT count(*) FROM outbox),
		(SELECT count(*) FROM generation_history WHERE stage='published_scene'),
		(SELECT published FROM daily_plans WHERE day='2027-01-01' AND lang='en'),
		(SELECT count(*) FROM pending_reviews)`).Scan(&lessons, &deliveries, &scenes, &published, &pending)
	if err != nil || lessons != 0 || deliveries != 0 || scenes != 0 || published != 0 || pending != 1 {
		t.Fatalf("lessons=%d deliveries=%d scenes=%d published=%d pending=%d: %v", lessons, deliveries, scenes, published, pending, err)
	}
}
