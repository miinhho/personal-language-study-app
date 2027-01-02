// Package generator coordinates one independent learning dialogue at a time.
// The model owns linguistic choices. Only the PC can publish a practice.
package generator

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/generator/plan"
	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
	"github.com/miinhho/personal-language-study-app/backend/internal/metrics"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
)

// Generate starts a fresh ACP session. The reviewer never sees the writer's
// instructions or any earlier verdict.
type Generate func(context.Context, string) (string, error)

// Publisher runs one publication plan against a durable store and a fresh agent per call.
type Publisher struct {
	// Zero uses a budget derived from the frozen plan for this language.
	DailyCalls int
	Request    Generate
	Now        func() time.Time
}

func (s Publisher) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

var ErrAssignmentsExhausted = errors.New("daily plan incomplete: all remaining assignments exhausted")
var ErrProvider = errors.New("generation provider failed")

// DefaultDailyCalls allows one retry per planned dialogue, with enough
// room for a replacement even on a single-dialogue day.
func DefaultDailyCalls(planned int) int {
	if planned <= 0 {
		return 0
	}
	return planned*2 + max(2, planned)
}

// Daily freezes the day's assignments once, including a zero allotment.
// A new date abandons any unfinished slots. Opening content later in the
// day does not expand the plan.
func (s Publisher) Daily(ctx context.Context, db, lex *sql.DB, lang string) error {
	return s.DailyForDay(ctx, db, lex, lang, s.now().Format(time.DateOnly))
}

// DailyForDay keeps the caller's quota check and the generation loop on the
// same date even if midnight passes while opening the dictionary.
func (s Publisher) DailyForDay(ctx context.Context, db, lex *sql.DB, lang, day string) (err error) {
	if lang != "en" && lang != "ja" {
		return errors.New("expected en or ja")
	}
	if s.now().Format(time.DateOnly) != day {
		return publication.ErrDayEnded
	}
	if err := publication.GenerationReady(ctx, db, day); err != nil {
		return err
	}
	owner := rand.Text()

	defer func() { err = errors.Join(err, publication.ReleaseGeneration(ctx, db, lang, owner)) }()
	for s.now().Format(time.DateOnly) == day {
		if err := publication.AcquireGeneration(ctx, db, lang, owner); err != nil {
			return err
		}
		plan, err := publication.DailyPlan(ctx, db, lang, day)
		if err != nil {
			return err
		}
		if plan == nil {
			plan, err = startDay(ctx, db, lex, lang, day, owner)
			if err != nil {
				return err
			}
		}
		remaining := len(plan.Assignments) - plan.Published
		if plan.Closed || remaining == 0 {
			return nil
		}
		// An import can temporarily fill the shelf. Keep the original plan
		// and pending work, without spending calls while there is no room.
		unread, err := learner.Unread(ctx, db, lang)
		if err != nil || unread >= plan.UnreadLimit {
			return err
		}
		if lex == nil {
			return errors.New("missing dictionary for unfinished daily plan")
		}
		if s.Request == nil {
			return errors.New("generation source is missing")
		}
		j, payload, err := s.nextJob(ctx, db, lang, plan)
		if err != nil {
			return err
		}
		limit := s.DailyCalls
		if limit == 0 {
			limit = DefaultDailyCalls(len(plan.Assignments))
		}
		m := manuscript{publisher: s, limit: limit, db: db, lex: lex, lang: lang, owner: owner, job: j, payload: payload}
		runCtx, trace := metrics.Begin(ctx)
		m.trace = trace
		err = m.run(runCtx)
		trace.Finish(ctx, lang, err != nil)
		if errors.Is(err, publication.ErrDayEnded) {
			return nil
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func startDay(ctx context.Context, db, lex *sql.DB, lang, day, owner string) (*publication.DayPlan, error) {
	quota, err := publication.DailyQuota(ctx, db, lang, day)
	if err != nil {
		return nil, err
	}
	var rows []string
	if quota > 0 {
		if lex == nil {
			return nil, errors.New("daily demand changed while opening dictionary")
		}
		assignments, err := plan.Lessons(ctx, db, lang, quota)
		if err != nil {
			return nil, err
		}
		for _, a := range assignments {
			row, err := json.Marshal(a)
			if err != nil {
				return nil, err
			}
			rows = append(rows, string(row))
		}
	}

	return publication.StartDay(ctx, db, lang, day, owner, rows)
}

func (s Publisher) nextJob(ctx context.Context, db *sql.DB, lang string, dayPlan *publication.DayPlan) (job, string, error) {
	var j job
	day := dayPlan.Day
	payload, err := publication.PendingReview(ctx, db, lang)
	if err != nil {
		return j, "", err
	}
	if payload != "" {
		stored := struct {
			*job
			Assignment struct {
				plan.Assignment
				retiredVocabulary
			}
		}{job: &j}
		if err = json.Unmarshal([]byte(payload), &stored, json.RejectUnknownMembers(true)); err != nil {
			return j, "", err
		}
		j.Assignment = stored.Assignment.Assignment
		if j.Calls < 1 || j.Calls > maxManuscriptCalls || (j.Approved && j.Draft == nil) || (j.Draft != nil && j.Feedback != "") {
			return j, "", errors.New("invalid pending draft")
		}
		if j.ID == "" || j.CreatedAt <= 0 || j.Day != day || j.Slot != dayPlan.Published {
			return j, "", errors.New("pending lesson does not match daily plan")
		}
	} else {
		j = job{ID: rand.Text(), CreatedAt: s.now().UnixMilli(), Day: day, Slot: dayPlan.Published}
		var task struct {
			assignment
			retiredVocabulary
		}
		if err = json.Unmarshal([]byte(dayPlan.Assignments[dayPlan.Published]), &task, json.RejectUnknownMembers(true)); err != nil {
			return j, "", err
		}
		if task.Exhausted {
			return j, "", ErrAssignmentsExhausted
		}
		j.Assignment = task.Assignment
		j.Feedback = task.RetryReason
		j.Replacement = task.RetryReason != ""
		// Include earlier publications from this same day in the writer's context.
		h, err := learner.ExposureHistory(ctx, db, lang)
		if err != nil {
			return j, "", err
		}
		j.Assignment.RecentSituations = h.RecentSituations[:min(12, len(h.RecentSituations))]
		j.Assignment.RecentOpenings = h.RecentOpenings
	}

	return j, payload, nil
}
