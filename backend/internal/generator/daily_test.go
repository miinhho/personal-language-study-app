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
)

func dailyTestDB(t *testing.T) (*sql.DB, *sql.DB) {
	t.Helper()
	db, err := database.Open(t.Context(), filepath.Join(t.TempDir(), "daily.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db, contentTestLex(t)
}

func writeLesson(t *testing.T, prompt string, n int) string {
	t.Helper()
	_, raw, ok := strings.Cut(prompt, "Production data: ")
	if !ok {
		t.Fatal("unexpected request", prompt)
	}
	var in struct {
		Assignment Assignment `json:"assignment"`
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		t.Fatal(err)
	}
	c := contentTestDraft(in.Assignment.Category)
	c.Title = fmt.Sprintf("도움 요청 %d", n)
	c.Tags = []string{"약속", "도움"}
	c.Lines[1].Text = fmt.Sprintf("Sure, meet me at %d.", n)
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

const approveLesson = `{"listeners":[["친구"],["나"]],"quotedAudience":[],"categoryConflict":"","participants":["친구","나"],"literal":"Meeting","setup":"","dialogue":"","cards":"","replace":false}`

func TestInterruptedRevisionResumesOnlyItsOwnSlot(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	at := time.Date(2026, 3, 1, 9, 0, 0, 0, time.FixedZone("KST", 9*3600))
	lost := errors.New("offline")
	calls := 0
	source := StockSource{Now: func() time.Time { return at }, Request: func(_ context.Context, prompt string) (string, error) {
		calls++
		switch calls {
		case 1, 3, 6, 8:
			if calls == 6 && !strings.Contains(prompt, `"stockLemmas":[`) {
				t.Fatal("second assignment did not see today's vocabulary")
			}
			if calls == 3 && (!strings.Contains(prompt, "Clarify the request") || !strings.Contains(prompt, `"prior"`)) {
				t.Fatal("missing revision context")
			}
			return writeLesson(t, prompt, calls), nil
		case 2:
			return `{"listeners":[["친구"],["나"]],"quotedAudience":[],"categoryConflict":"","participants":["친구","나"],"literal":"Meeting","setup":"","dialogue":"Clarify the request","cards":"","replace":false}`, nil
		case 4:
			return "", lost
		case 5, 7, 9:
			if !strings.HasPrefix(prompt, "Review one") || strings.Contains(prompt, "Clarify the request") {
				t.Fatal("expected independent review")
			}
			return approveLesson, nil
		}
		t.Fatalf("unexpected call %d", calls)
		return "", nil
	}}
	if err := source.Daily(ctx, db, lex, "en"); !errors.Is(err, lost) {
		t.Fatal(err)
	}
	if n, err := database.Unread(ctx, db, "en"); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	for range 2 {
		if err := source.Daily(ctx, db, lex, "en"); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := database.Unread(ctx, db, "en"); err != nil || n != 3 || calls != 9 {
		t.Fatal(n, err, calls)
	}
}

func TestDayBoundaryNeverPublishesLateOrCatchesUp(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	day := time.Date(2026, 3, 1, 23, 59, 0, 0, time.FixedZone("KST", 9*3600))
	n := 0
	source := StockSource{Now: func() time.Time { return day }, Request: func(_ context.Context, prompt string) (string, error) {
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
		if got, err := database.Unread(ctx, db, "en"); err != nil || got != want {
			t.Fatal(got, err)
		}
	}
	if n != 4 {
		t.Fatal("reused stale draft or generated missed days", n)
	}
}

func TestBrokenVerdictsCannotBlockRemainingLessons(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	written, reviews := 0, 0
	source := StockSource{Request: func(_ context.Context, prompt string) (string, error) {
		if strings.HasPrefix(prompt, "Produce one") {
			written++
			return writeLesson(t, prompt, written), nil
		}
		reviews++
		if written <= 2 {
			return `{"decision":"approve","feedback":null}`, nil
		}
		return approveLesson, nil
	}}
	if err := source.Daily(ctx, db, lex, "en"); err != nil {
		t.Fatal(err)
	}
	if n, err := database.Unread(ctx, db, "en"); err != nil || n != 3 || written != 5 || reviews != 7 {
		t.Fatal(n, written, reviews, err)
	}
}

func TestExhaustedWorkRotatesAndRemainsAvailableAfterRestart(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	at := time.Date(2027, 1, 3, 12, 0, 0, 0, time.Local)
	var categories []string
	source := StockSource{Now: func() time.Time { return at }, Request: func(_ context.Context, prompt string) (string, error) {
		if strings.HasPrefix(prompt, producerInstructions) {
			draft := writeLesson(t, prompt, len(categories)+1)
			var c Content
			if err := json.Unmarshal([]byte(draft), &c); err != nil {
				t.Fatal(err)
			}
			categories = append(categories, c.Category)
			return draft, nil
		}
		if len(categories) <= 6 {
			return strings.Replace(approveLesson, `"categoryConflict":""`, `"categoryConflict":"different topic"`, 1), nil
		}
		return approveLesson, nil
	}}
	if err := source.Daily(ctx, db, lex, "en"); err == nil || !strings.Contains(err.Error(), "daily plan incomplete") {
		t.Fatal(err)
	}
	if n, err := database.DailyQuota(ctx, db, "en", "2027-01-03"); err != nil || n != 3 || len(categories) != 6 {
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
	if n, err := database.Unread(ctx, db, "en"); err != nil || n != 3 {
		t.Fatal(n, err)
	}
}

func TestNoReviewOrChargeForYesterdayAfterMidnight(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	now := time.Date(2026, 2, 28, 23, 59, 0, 0, time.FixedZone("KST", 9*3600))
	charged := 0
	s := StockSource{Now: func() time.Time { return now }, BeforeCall: func(_ context.Context, day string) error {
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

func TestEveryReviewViewMustPass(t *testing.T) {
	for _, field := range []string{"setup", "dialogue", "cards"} {
		key := `"` + field + `":""`
		issue := strings.Replace(approveLesson, key, `"`+field+`":"repair"`, 1)
		if v, err := readVerdict(issue, 2); err != nil || v.Decision != "revise" || v.Feedback != "repair" {
			t.Fatal(v, err)
		}
		if _, err := readVerdict(strings.Replace(approveLesson, key+",", "", 1), 2); err == nil {
			t.Fatal(field)
		}
	}
	if _, err := readVerdict(strings.Replace(approveLesson, "false", "true", 1), 2); err == nil {
		t.Fatal("unexplained rejection")
	}
}

func TestTechnicalRepairDoesNotConsumeEditorialRevision(t *testing.T) {
	db, lex := dailyTestDB(t)
	calls := 0
	source := StockSource{Request: func(_ context.Context, prompt string) (string, error) {
		calls++
		switch calls {
		case 1:
			return strings.Replace(writeLesson(t, prompt, 1), `"sense":"bank"`, `"sense":"missing"`, 1), nil
		case 2, 4:
			if !strings.HasPrefix(prompt, editorInstructions) {
				t.Fatal("expected editor")
			}
			if calls == 4 && !strings.Contains(prompt, "Clarify") {
				t.Fatal("missing editorial feedback")
			}
			return writeLesson(t, prompt, 1), nil
		case 3:
			return strings.Replace(approveLesson, `"dialogue":""`, `"dialogue":"Clarify"`, 1), nil
		case 6, 8:
			return writeLesson(t, prompt, calls), nil
		default:
			return approveLesson, nil
		}
	}}
	if err := source.Daily(t.Context(), db, lex, "en"); err != nil || calls != 9 {
		t.Fatal(calls, err)
	}
}

func TestBrokenEditRetainsFeedbackWhenResuming(t *testing.T) {
	db, lex := dailyTestDB(t)
	calls := 0
	offline := errors.New("offline")
	source := StockSource{Request: func(_ context.Context, prompt string) (string, error) {
		calls++
		switch calls {
		case 1, 7, 9:
			return writeLesson(t, prompt, calls), nil
		case 2:
			return strings.Replace(approveLesson, `"setup":""`, `"setup":"Fix the timing"`, 1), nil
		case 3:
			return `{"lines":[`, nil
		case 4, 5:
			for _, key := range []string{"Fix the timing", "complete JSON", "도움 요청 1"} {
				if !strings.Contains(prompt, key) {
					t.Fatalf("missing %s on call %d", key, calls)
				}
			}
			if calls == 4 {
				return "", offline
			}
			return writeLesson(t, prompt, 1), nil
		default:
			return approveLesson, nil
		}
	}}
	if err := source.Daily(t.Context(), db, lex, "en"); !errors.Is(err, offline) {
		t.Fatal(err)
	}
	if err := source.Daily(t.Context(), db, lex, "en"); err != nil || calls != 10 {
		t.Fatal(calls, err)
	}
}

func TestReplacementAvoidsRejectedPremiseAfterRestart(t *testing.T) {
	db, lex := dailyTestDB(t)
	calls := 0
	offline := errors.New("offline")
	source := StockSource{Request: func(_ context.Context, prompt string) (string, error) {
		calls++
		if !strings.Contains(prompt, `"catalog":[`) {
			t.Fatal("missing category context")
		}
		switch calls {
		case 1, 6, 8:
			if strings.Contains(prompt, "wrong category") {
				t.Fatal("feedback leaked across slots")
			}
			return writeLesson(t, prompt, calls), nil
		case 2:
			return `{"listeners":[["친구"],["나"]],"quotedAudience":[],"categoryConflict":"","participants":["친구","나"],"literal":"At school","setup":"wrong category","cards":"","dialogue":"","replace":true}`, nil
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

func TestReplacementReceivesItsOwnEditorialBudget(t *testing.T) {
	db, lex := dailyTestDB(t)
	calls := 0
	revise := strings.Replace(approveLesson, `"cards":""`, `"cards":"Fix cards"`, 1)
	source := StockSource{Request: func(_ context.Context, prompt string) (string, error) {
		calls++
		switch calls {
		case 1, 5, 11, 13:
			if !strings.HasPrefix(prompt, producerInstructions) {
				t.Fatal("expected new writer", calls)
			}
			return writeLesson(t, prompt, calls), nil
		case 3, 7, 9, 15, 17:
			if !strings.HasPrefix(prompt, editorInstructions) {
				t.Fatal("expected editor", calls)
			}
			return writeLesson(t, prompt, calls), nil
		case 2, 6, 8, 14, 16:
			return revise, nil
		case 4:
			return strings.Replace(revise, "false", "true", 1), nil
		case 10, 12, 18:
			return approveLesson, nil
		default:
			t.Fatalf("unbounded work %d", calls)
			return "", nil
		}
	}}
	if err := source.Daily(t.Context(), db, lex, "en"); err != nil || calls != 18 {
		t.Fatal(calls, err)
	}
	n, err := database.Unread(t.Context(), db, "en")
	if err != nil || n != 3 {
		t.Fatal(n, err)
	}
}

func TestAuditIncludesSilentAddressees(t *testing.T) {
	raw := strings.Replace(approveLesson, `["친구","나"]`, `["친구","나","직원"]`, 1)
	v, err := readVerdict(raw, 2)
	if err != nil || v.Decision != "revise" || !strings.Contains(v.Feedback, "직원") {
		t.Fatal(v, err)
	}
}

func TestCategoryConflictNeedsReplacementAndQuotedAudienceIsSeparate(t *testing.T) {
	raw := strings.Replace(approveLesson, `"quotedAudience":[]`, `"quotedAudience":["안내문 독자"]`, 1)
	if v, err := readVerdict(raw, 2); err != nil || v.Decision != "approve" {
		t.Fatal(v, err)
	}
	raw = strings.Replace(raw, `"categoryConflict":""`, `"categoryConflict":"다른 분류의 활동"`, 1)
	if v, err := readVerdict(raw, 2); err != nil || v.Decision != "reject" {
		t.Fatal(v, err)
	}
}

func TestOneBubbleCannotAddressTwoListeners(t *testing.T) {
	raw := strings.Replace(approveLesson, `[["친구"]`, `[["친구","직원"]`, 1)
	if _, err := readVerdict(raw, 2); err == nil {
		t.Fatal("inconsistent cast accepted")
	}
	raw = strings.Replace(raw, `"participants":["친구","나"]`, `"participants":["친구","나","직원"]`, 1)
	if v, err := readVerdict(raw, 2); err != nil || v.Decision != "revise" {
		t.Fatal(v, err)
	}
	if _, err := readVerdict(approveLesson, 3); err == nil {
		t.Fatal("missing line accepted")
	}
}

func TestInconsistentListenerAcrossTurnsRequiresFreshReview(t *testing.T) {
	raw := strings.Replace(approveLesson, `[["친구"],["나"]]`, `[["친구"],["나"],["직원"]]`, 1)
	if _, err := readVerdict(raw, 3); err == nil {
		t.Fatal("unknown live listener accepted")
	}
}

func TestInconsistentCastRetriesReviewOnly(t *testing.T) {
	db, lex := dailyTestDB(t)
	written, reviews := 0, 0
	source := StockSource{Request: func(_ context.Context, prompt string) (string, error) {
		if strings.HasPrefix(prompt, "Produce one") {
			written++
			return writeLesson(t, prompt, written), nil
		}
		reviews++
		if reviews == 1 {
			return strings.Replace(approveLesson, `[["친구"]`, `[["직원"]`, 1), nil
		}
		return approveLesson, nil
	}}
	if err := source.Daily(t.Context(), db, lex, "en"); err != nil || written != 3 || reviews != 4 {
		t.Fatal(written, reviews, err)
	}
}
