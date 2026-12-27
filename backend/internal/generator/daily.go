// Package generator coordinates one independent learning dialogue at a time.
// The model owns linguistic choices. Only the PC can publish a practice.
package generator

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/generator/plan"
	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
)

// Generate starts a fresh ACP session. The reviewer never sees the writer's
// instructions or any earlier verdict.
type Generate func(context.Context, string) (string, error)

// Publisher runs one publication plan against a durable store and a fresh agent per call.
type Publisher struct {
	// BeforeCall atomically charges this plan day just before an ACP request.
	BeforeCall func(context.Context, string) error
	Request    Generate
	Now        func() time.Time
}

func (s Publisher) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s Publisher) call(ctx context.Context, day, role, prompt string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if s.now().Format(time.DateOnly) != day {
		return "", publication.ErrDayEnded
	}
	if s.BeforeCall != nil {
		if err := s.BeforeCall(ctx, day); err != nil {
			return "", err
		}
		// A reservation can wait for the SQLite writer through midnight.
		// Keep the durable charge on its original day, but never send the
		// expired request or spend any of tomorrow's budget on it.
		if s.now().Format(time.DateOnly) != day {
			return "", publication.ErrDayEnded
		}
	}
	raw, err := s.Request(ctx, prompt)
	if err != nil {
		return "", fmt.Errorf("%s: %w", role, err)
	}
	return raw, nil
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
	failed := 0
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
		// Standalone callers without a budget must not loop forever if a
		// provider repeatedly fails every assignment and its replacement.
		if s.BeforeCall == nil && failed >= 2*remaining {
			return fmt.Errorf("daily plan incomplete: %d assignments still awaiting publication", remaining)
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
		m := manuscript{publisher: s, db: db, lex: lex, lang: lang, owner: owner, job: j, payload: payload}
		published, err := m.run(ctx)
		if errors.Is(err, publication.ErrDayEnded) {
			return nil
		}
		if err != nil {
			return err
		}
		if published {
			failed = 0
		} else {
			failed++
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
		assignments, err := plan.Lessons(ctx, db, lex, lang, quota)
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

func (s Publisher) nextJob(ctx context.Context, db *sql.DB, lang string, plan *publication.DayPlan) (job, string, error) {
	var j job
	day := plan.Day
	payload, err := publication.PendingReview(ctx, db, lang)
	if err != nil {
		return j, "", err
	}
	if payload != "" {
		if err = json.Unmarshal([]byte(payload), &j, json.RejectUnknownMembers(true)); err != nil {
			return j, "", err
		}
		switch j.Stage {
		case editorial:
		case transcript, approved:
			if j.Draft == nil || j.Feedback != "" || (j.Stage == approved && j.InvalidReview) {
				return j, "", errors.New("pending review requires an unchanged draft")
			}
		default:
			return j, "", errors.New("unknown pending review stage")
		}
		if j.Edits < 0 || j.Edits > 2 {
			return j, "", errors.New("invalid editorial revision count")
		}
		if j.ID == "" || j.CreatedAt <= 0 || j.Day != day || j.Slot != plan.Published {
			return j, "", errors.New("pending lesson does not match daily plan")
		}
	} else {
		j = job{ID: rand.Text(), CreatedAt: s.now().UnixMilli(), Day: day, Slot: plan.Published}
		if err = json.Unmarshal([]byte(plan.Assignments[plan.Published]), &j.Assignment); err != nil {
			return j, "", err
		}
		// Include earlier publications from this same day in the writer's context.
		h, err := learner.ExposureHistory(ctx, db, lang)
		if err != nil {
			return j, "", err
		}
		j.Assignment.StockLemmas = h.StockLemmas
		j.Assignment.RecentSituations = h.RecentSituations[:min(12, len(h.RecentSituations))]
		j.Assignment.RecentOpenings = h.RecentOpenings
		if plan.Failures > 0 {
			j.Feedback = "The previous attempt was not published. Choose a different premise and conversational goal within this category."
		}
	}

	return j, payload, nil
}
