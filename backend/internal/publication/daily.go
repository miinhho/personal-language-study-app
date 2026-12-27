package publication

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// A plan freezes the policy and set of assignments for one local day.
// Assignments[:Published] are complete. The remaining suffix is a work queue.
// A later plan closes this date. Closed dates with no plan have nil assignments,
// distinct from a recorded zero target (an empty array).
type DayPlan struct {
	Day                 string
	Daily, UnreadLimit  int
	Assignments         []string
	Published, Failures int
	Closed              bool
}

type dayReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// DailyPlan returns the requested date's record, or nil if planning can start.
// A clock rollback cannot reopen a previous day or erase its progress.
func DailyPlan(ctx context.Context, db *sql.DB, lang, day string) (*DayPlan, error) {
	return readPlan(ctx, db, lang, day)
}

func readPlan(ctx context.Context, q dayReader, lang, day string) (*DayPlan, error) {
	if _, err := time.Parse(time.DateOnly, day); err != nil || !studyLanguage(lang) {
		return nil, errors.New("invalid generation day or language")
	}
	var plan DayPlan
	var assignments string
	// Read progress and eligibility in the same snapshot. If no row matches
	// exactly, the next row (if any) proves this date was skipped.
	err := q.QueryRowContext(ctx, `SELECT day,daily,unread_limit,assignments,published,failures,
        EXISTS(SELECT 1 FROM daily_plans WHERE lang=?1 AND day>?2)
        FROM daily_plans WHERE lang=?1 AND day>=?2 ORDER BY day LIMIT 1`, lang, day).
		Scan(&plan.Day, &plan.Daily, &plan.UnreadLimit, &assignments, &plan.Published, &plan.Failures, &plan.Closed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if plan.Day > day {
		return &DayPlan{Day: day, Closed: true}, nil
	}
	if err := json.Unmarshal([]byte(assignments), &plan.Assignments); err != nil {
		return nil, err
	}
	return &plan, nil
}

// The local date determines eligibility only. Travel can move it backward,
// so choose the latest eligible setting by instant, regardless of upload order.
func effectivePolicy(ctx context.Context, q dayReader, lang, day string) (int, int, error) {
	g, _, err := readSettings(ctx, q, lang, day)
	return g.Daily, g.UnreadLimit, err
}

// An empty cutoff includes settings waiting to take effect on a future day.
func readSettings(ctx context.Context, q dayReader, lang, before string) (wire.Generation, string, error) {
	var g wire.Generation
	var changed string
	err := q.QueryRowContext(ctx, `SELECT json_extract(payload,'$.generation.daily'),
        json_extract(payload,'$.generation.unreadLimit'), json_extract(payload,'$.day') FROM events
        WHERE lang=?1 AND kind='generation' AND (?2='' OR json_extract(payload,'$.day') < ?2)
        ORDER BY occurred_at DESC, id DESC LIMIT 1`, lang, before).Scan(&g.Daily, &g.UnreadLimit, &changed)
	if errors.Is(err, sql.ErrNoRows) {
		return wire.Generation{Daily: 3, UnreadLimit: 21}, "", nil
	}
	if err != nil {
		return g, "", err
	}
	if _, err := time.Parse(time.DateOnly, changed); err != nil || g.Daily < 0 || g.Daily > 10 || g.UnreadLimit < 1 || g.UnreadLimit > 100 {
		return g, "", errors.New("invalid daily generation policy")
	}
	return g, changed, nil
}

func availableSlots(ctx context.Context, q dayReader, lang string, remaining, limit int) (int, error) {
	if remaining == 0 {
		return 0, nil
	}
	unread, err := learner.Unread(ctx, q, lang)
	if err != nil {
		return 0, err
	}
	return min(remaining, max(0, limit-unread)), nil
}

// DailyQuota reports the remaining capacity without creating a plan.
func DailyQuota(ctx context.Context, db *sql.DB, lang, day string) (int, error) {
	plan, err := readPlan(ctx, db, lang, day)
	if err != nil {
		return 0, err
	}
	if plan != nil {
		if plan.Closed {
			return 0, nil
		}
		return availableSlots(ctx, db, lang, len(plan.Assignments)-plan.Published, plan.UnreadLimit)
	}
	daily, limit, err := effectivePolicy(ctx, db, lang, day)
	if err != nil {
		return 0, err
	}
	return availableSlots(ctx, db, lang, daily, limit)
}

// StartDay rechecks capacity under the writer lock. A full shelf or paused
// production creates a real, empty plan. Reading later cannot expand it.
func StartDay(ctx context.Context, db *sql.DB, lang, day, owner string, assignments []string) (*DayPlan, error) {
	if owner == "" {
		return nil, errors.New("missing generation owner")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := lockReviewLease(ctx, tx, lang, owner); err != nil {
		return nil, err
	}
	plan, err := readPlan(ctx, tx, lang, day)
	if err != nil || plan != nil {
		return plan, err
	}
	daily, limit, err := effectivePolicy(ctx, tx, lang, day)
	if err != nil {
		return nil, err
	}
	quota, err := availableSlots(ctx, tx, lang, daily, limit)
	if err != nil {
		return nil, err
	}
	// An open or settings event may have arrived while planning. Never
	// silently freeze fewer assignments than the policy now requires.
	if len(assignments) < quota {
		return nil, fmt.Errorf("daily plan needs %d assignments, got %d", quota, len(assignments))
	}
	frozen := append([]string{}, assignments[:quota]...)
	for i, a := range frozen {
		if !json.Valid([]byte(a)) {
			return nil, fmt.Errorf("invalid assignment %d", i)
		}
	}
	raw, err := json.Marshal(frozen)
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO archived_reviews(lang,payload,archived_at)
        SELECT lang,payload,? FROM pending_reviews WHERE lang=?`, time.Now().UnixMilli(), lang); err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM pending_reviews WHERE lang=?", lang); err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO daily_plans(lang,day,daily,unread_limit,assignments)
        VALUES(?,?,?,?,?)`, lang, day, daily, limit, string(raw)); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &DayPlan{Day: day, Daily: daily, UnreadLimit: limit, Assignments: frozen}, nil
}

var ErrDayEnded = errors.New("local date changed during generation")

// FinishSlot consumes the lease, staged job and attempt together with any
// published practice. Transport or storage errors leave all three intact.
func FinishSlot(ctx context.Context, db *sql.DB, lang, day, owner, payload string, slot int, p *wire.Practice, scene, replacement string, now func() time.Time) (bool, error) {
	var job struct {
		ID   string
		Day  string `json:"day"`
		Slot *int   `json:"slot"`
	}
	if owner == "" || slot < 0 || json.Unmarshal([]byte(payload), &job) != nil || job.Day != day || job.Slot == nil || *job.Slot != slot {
		return false, errors.New("staged job does not match day and slot")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if err := removeReview(ctx, tx, lang, payload); err != nil {
		return false, err
	}
	plan, err := readPlan(ctx, tx, lang, day)
	if err != nil {
		return false, err
	}
	if plan == nil || plan.Closed || plan.Published != slot || slot >= len(plan.Assignments) {
		return false, errors.New("daily slot is no longer active")
	}
	if err := consumeGeneration(ctx, tx, lang, owner); err != nil {
		return false, err
	}
	var published bool
	if p != nil {
		if p.Lang != lang || (job.ID != "" && job.ID != p.ID) {
			return false, errors.New("practice does not match staged job")
		}
		published, err = publishReviewed(ctx, tx, *p, scene, plan.UnreadLimit)
		if err != nil {
			return false, err
		}
	}
	switch {
	case published:
		plan.Published++
		plan.Failures = 0
	case plan.Failures == 1:
		// Let other assignments run before another pair of attempts.
		queue := plan.Assignments[slot:]
		first := queue[0]
		copy(queue, queue[1:])
		queue[len(queue)-1] = first
		plan.Failures = 0
	default:
		plan.Failures = 1
		if replacement != "" {
			if _, err = tx.ExecContext(ctx, "INSERT INTO pending_reviews(lang,payload) VALUES(?,?)", lang, replacement); err != nil {
				return false, err
			}
		}
	}
	raw, err := json.Marshal(plan.Assignments)
	if err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE daily_plans SET assignments=?,published=?,failures=?
        WHERE lang=? AND day=?`, string(raw), plan.Published, plan.Failures, lang, day); err != nil {
		return false, err
	}
	// Lock acquisition and writing the practice and outbox may span midnight.
	// The entire slot must still belong to the active day at commit time.
	if now().Format(time.DateOnly) != day {
		return false, ErrDayEnded
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return published, nil
}
