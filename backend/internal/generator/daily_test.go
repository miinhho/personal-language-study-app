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

const approveLesson = `{"listeners":[["B"],["A"]],"quotedAudience":[],"categoryConflict":"","participants":["B","A"],"literal":"Meeting","setup":"","dialogue":"","cards":[],"replace":false}`

// Keep the editorial scripts independent of the final check. Each fixture
// publishes three lessons and must request exactly three coherence checks.
func withCoherenceChecks(t *testing.T, editorial Generate) Generate {
	t.Helper()
	checks := 0
	t.Cleanup(func() {
		if checks != 3 {
			t.Errorf("got %d final coherence checks, want 3", checks)
		}
	})
	return func(ctx context.Context, prompt string) (string, error) {
		if strings.HasPrefix(prompt, "You are a critical native dialogue editor") {
			checks++
			return `{"question":"도움을 받을 수 있을까?","answer":"만나자고 답했다.","gap":""}`, nil
		}
		return editorial(ctx, prompt)
	}
}

func TestInterruptedRevisionResumesOnlyItsOwnSlot(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	at := time.Date(2026, 3, 1, 9, 0, 0, 0, time.FixedZone("KST", 9*3600))
	lost := errors.New("offline")
	calls := 0
	source := Publisher{Now: func() time.Time { return at }, Request: withCoherenceChecks(t, func(_ context.Context, prompt string) (string, error) {
		calls++
		switch calls {
		case 1, 3, 6, 8:
			if calls == 6 && !strings.Contains(prompt, `"stockLemmas":[`) {
				t.Fatal("second assignment did not see today's vocabulary")
			}
			if calls == 3 && (strings.Contains(prompt, "invalid citation") || !strings.Contains(prompt, "Clarify the request") || !strings.Contains(prompt, `"prior"`)) {
				t.Fatal("missing revision context")
			}
			return writeLesson(t, prompt, calls), nil
		case 2:
			return `{"listeners":[["B"],["A"]],"quotedAudience":[],"categoryConflict":"","participants":["B","A"],"literal":"Meeting","setup":"","dialogue":"Clarify the request","cards":[{"line":0,"surface":"틀린 인용","field":"meaning","replacement":"수정","reason":"invalid citation"}],"replace":false}`, nil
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
	})}
	if err := source.Daily(ctx, db, lex, "en"); !errors.Is(err, lost) {
		t.Fatal(err)
	}
	if n, err := learner.Unread(ctx, db, "en"); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	for range 2 {
		if err := source.Daily(ctx, db, lex, "en"); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := learner.Unread(ctx, db, "en"); err != nil || n != 3 || calls != 9 {
		t.Fatal(n, err, calls)
	}
}

func TestDayBoundaryNeverPublishesLateOrCatchesUp(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	day := time.Date(2026, 3, 1, 23, 59, 0, 0, time.FixedZone("KST", 9*3600))
	n := 0
	source := Publisher{Now: func() time.Time { return day }, Request: withCoherenceChecks(t, func(_ context.Context, prompt string) (string, error) {
		if strings.HasPrefix(prompt, "Produce one") {
			n++
			return writeLesson(t, prompt, n), nil
		}
		if n == 1 {
			day = day.AddDate(0, 0, 4)
		}
		return approveLesson, nil
	})}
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

func TestBrokenVerdictsCannotBlockRemainingLessons(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	written, reviews := 0, 0
	source := Publisher{Request: withCoherenceChecks(t, func(_ context.Context, prompt string) (string, error) {
		if strings.HasPrefix(prompt, "Produce one") {
			written++
			return writeLesson(t, prompt, written), nil
		}
		reviews++
		if written <= 2 {
			return `{"decision":"approve","feedback":null}`, nil
		}
		return approveLesson, nil
	})}
	if err := source.Daily(ctx, db, lex, "en"); err != nil {
		t.Fatal(err)
	}
	if n, err := learner.Unread(ctx, db, "en"); err != nil || n != 3 || written != 5 || reviews != 7 {
		t.Fatal(n, written, reviews, err)
	}
}

func TestExhaustedWorkRotatesAndRemainsAvailableAfterRestart(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	at := time.Date(2027, 1, 3, 12, 0, 0, 0, time.Local)
	var categories []string
	source := Publisher{Now: func() time.Time { return at }, Request: withCoherenceChecks(t, func(_ context.Context, prompt string) (string, error) {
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
			return strings.Replace(approveLesson, `"categoryConflict":""`, `"categoryConflict":"different topic"`, 1), nil
		}
		return approveLesson, nil
	})}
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
	s := Publisher{Now: func() time.Time { return now }, BeforeCall: func(_ context.Context, day string) error {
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

func TestTechnicalRepairDoesNotConsumeEditorialRevision(t *testing.T) {
	db, lex := dailyTestDB(t)
	calls := 0
	source := Publisher{Request: withCoherenceChecks(t, func(_ context.Context, prompt string) (string, error) {
		calls++
		switch calls {
		case 1:
			return strings.Replace(writeLesson(t, prompt, 1), `"sense":"bank"`, `"sense":"missing"`, 1), nil
		case 2, 4:
			if !strings.HasPrefix(prompt, "Produce one corrected edition") {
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
	})}
	if err := source.Daily(t.Context(), db, lex, "en"); err != nil || calls != 9 {
		t.Fatal(calls, err)
	}
}

func TestBrokenEditRetainsFeedbackWhenResuming(t *testing.T) {
	db, lex := dailyTestDB(t)
	calls := 0
	offline := errors.New("offline")
	source := Publisher{Request: withCoherenceChecks(t, func(_ context.Context, prompt string) (string, error) {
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
	})}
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
	source := Publisher{Request: withCoherenceChecks(t, func(_ context.Context, prompt string) (string, error) {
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
			return `{"listeners":[["B"],["A"]],"quotedAudience":[],"categoryConflict":"wrong category","participants":["B","A"],"literal":"At school","setup":"","cards":[],"dialogue":"","replace":true}`, nil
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
	})}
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
	revise := strings.Replace(approveLesson, `"dialogue":""`, `"dialogue":"Fix dialogue"`, 1)
	source := Publisher{Request: withCoherenceChecks(t, func(_ context.Context, prompt string) (string, error) {
		calls++
		switch calls {
		case 1, 5, 11, 13:
			if !strings.HasPrefix(prompt, "Produce one short dialogue") {
				t.Fatal("expected new writer", calls)
			}
			return writeLesson(t, prompt, calls), nil
		case 3, 7, 9, 15, 17:
			if !strings.HasPrefix(prompt, "Produce one corrected edition") {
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
	})}
	if err := source.Daily(t.Context(), db, lex, "en"); err != nil || calls != 18 {
		t.Fatal(calls, err)
	}
	n, err := learner.Unread(t.Context(), db, "en")
	if err != nil || n != 3 {
		t.Fatal(n, err)
	}
}

func TestInconsistentCastRetriesReviewOnly(t *testing.T) {
	db, lex := dailyTestDB(t)
	written, reviews := 0, 0
	source := Publisher{Request: withCoherenceChecks(t, func(_ context.Context, prompt string) (string, error) {
		if strings.HasPrefix(prompt, "Produce one") {
			written++
			return writeLesson(t, prompt, written), nil
		}
		reviews++
		if reviews == 1 {
			return strings.Replace(approveLesson, `[["B"]`, `[["C"]`, 1), nil
		}
		return approveLesson, nil
	})}
	if err := source.Daily(t.Context(), db, lex, "en"); err != nil || written != 3 || reviews != 4 {
		t.Fatal(written, reviews, err)
	}
}

func TestInvalidReportBudgetBelongsToReviewedVersion(t *testing.T) {
	db, lex := dailyTestDB(t)
	writes, reviews := 0, 0
	source := Publisher{Request: withCoherenceChecks(t, func(_ context.Context, prompt string) (string, error) {
		if strings.HasPrefix(prompt, "Produce one") {
			writes++
			if writes == 2 && !strings.HasPrefix(prompt, "Produce one corrected") {
				t.Fatal("discarded valid draft")
			}
			return writeLesson(t, prompt, writes), nil
		}
		reviews++
		switch reviews {
		case 1, 3:
			return "{}", nil
		case 2:
			return strings.Replace(approveLesson, `"dialogue":""`, `"dialogue":"clarify timing"`, 1), nil
		}
		return approveLesson, nil
	})}
	if err := source.Daily(t.Context(), db, lex, "en"); err != nil || writes != 4 || reviews != 6 {
		t.Fatal(writes, reviews, err)
	}
}

func TestSenseReviewOutagePreservesDraftAndRoutesFindingToEditor(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	writes, reviews := 0, 0
	propose := strings.Replace(approveLesson, `"cards":[]`, `"cards":[{"line":0,"surface":"bank on","field":"sense","replacement":"train","reason":"다른 뜻을 선택하세요."}]`, 1)
	source := Publisher{Request: withCoherenceChecks(t, func(_ context.Context, prompt string) (string, error) {
		if strings.HasPrefix(prompt, "Produce one") {
			if strings.Contains(prompt, "corrected edition") {
				if writes != 1 || !strings.Contains(prompt, "다른 뜻을 선택하세요.") || strings.Contains(prompt, "train") {
					t.Fatal("editor must receive the objection without the unrelated sense")
				}
			} else if writes == 1 {
				t.Fatal("lost the draft under review")
			}
			writes++
			return writeLesson(t, prompt, writes), nil
		}
		reviews++
		if reviews == 1 {
			// The dictionary was available when preparing the review, but disappears
			// before validating the agent's proposed replacement.
			if _, err := lex.Exec("ALTER TABLE senses RENAME TO unavailable"); err != nil {
				t.Fatal(err)
			}
		}
		if reviews <= 2 {
			return propose, nil
		}
		return approveLesson, nil
	})}
	if err := source.Daily(ctx, db, lex, "en"); err == nil || !strings.Contains(err.Error(), "check proposed sense") {
		t.Fatal(err)
	}
	pending, err := publication.PendingReview(ctx, db, "en")
	if err != nil {
		t.Fatal(err)
	}
	var j job
	if err := json.Unmarshal([]byte(pending), &j); err != nil || j.Draft == nil || j.InvalidReview || j.Edits != 0 {
		t.Fatal(pending, err)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM generation_history WHERE stage='reviewer'").Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
	if _, err := lex.Exec("ALTER TABLE unavailable RENAME TO senses"); err != nil {
		t.Fatal(err)
	}
	// Review the edited version independently before checking the transcript.
	if err := source.Daily(ctx, db, lex, "en"); err != nil || writes != 4 || reviews != 5 {
		t.Fatal(writes, reviews, err)
	}
}

func TestApprovedDraftRetriesPublicationWithoutRepeatingReview(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	if _, err := db.Exec(`CREATE TRIGGER fail_once BEFORE INSERT ON outbox BEGIN SELECT RAISE(ABORT,'delivery blocked'); END`); err != nil {
		t.Fatal(err)
	}
	writes, reviews := 0, 0
	source := Publisher{Request: withCoherenceChecks(t, func(_ context.Context, prompt string) (string, error) {
		if strings.HasPrefix(prompt, "Review one") {
			reviews++
			return approveLesson, nil
		}
		writes++
		return writeLesson(t, prompt, writes), nil
	})}
	if err := source.Daily(ctx, db, lex, "en"); err == nil || !strings.Contains(err.Error(), "delivery blocked") {
		t.Fatal(err)
	}
	raw, err := publication.PendingReview(ctx, db, "en")
	var pending job
	if err != nil || json.Unmarshal([]byte(raw), &pending) != nil || pending.Stage != approved || pending.Draft == nil {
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

func TestSetupCorrectionKeepsDialogueAndRequiresFreshReview(t *testing.T) {
	db, lex := dailyTestDB(t)
	calls := 0
	const newScene = "친구 두 사람이 학교에서 만났다."
	source := Publisher{Now: func() time.Time { return time.Date(2026, 3, 1, 9, 0, 0, 0, time.Local) }, Request: withCoherenceChecks(t, func(_ context.Context, prompt string) (string, error) {
		calls++
		switch calls {
		case 1, 4, 6:
			return writeLesson(t, prompt, calls), nil
		case 2:
			return strings.NewReplacer(`"setup":""`, `"setup":"premature answer","correctedSituation":"`+newScene+`"`, `"replace":false`, `"replace":true`).Replace(approveLesson), nil
		case 3:
			if !strings.HasPrefix(prompt, "Review one") || !strings.Contains(prompt, newScene) || !strings.Contains(prompt, "meet me at 1.") || strings.Contains(prompt, "premature answer") {
				t.Fatal("expected blind review of the same dialogue and corrected introduction")
			}
		case 5, 7:
		default:
			t.Fatal("unexpected extra request")
		}
		return approveLesson, nil
	})}
	if err := source.Daily(t.Context(), db, lex, "en"); err != nil {
		t.Fatal(err)
	}
	if calls != 7 {
		t.Fatal(calls)
	}
}
