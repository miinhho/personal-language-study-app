// Package generator coordinates one independent learning dialogue at a time.
// The model owns linguistic choices. Only the PC can publish a practice.
package generator

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

//go:embed categories.txt
var catalog string

func categories() []string {
	return strings.Split(strings.ReplaceAll(strings.TrimSpace(catalog), "\r", ""), "\n")
}

// Generate starts a fresh ACP session. The reviewer never sees the writer's
// instructions or any earlier verdict.
type Generate func(context.Context, string) (string, error)
type StockSource struct {
	// BeforeCall atomically charges this plan day just before an ACP request.
	BeforeCall func(context.Context, string) error
	Request    Generate
	Now        func() time.Time
}

func (s StockSource) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// The reviewer supplies separate findings. Only the PC decides whether
// every learner-facing view passed. Persist both findings and disposition.
type verdict struct {
	Decision string       `json:"decision"`
	Feedback string       `json:"feedback"`
	Review   reviewReport `json:"review"`
}

type reviewReport struct {
	Listeners        [][]string `json:"listeners"`
	QuotedAudience   []string   `json:"quotedAudience"`
	CategoryConflict *string    `json:"categoryConflict"`
	Participants     []string   `json:"participants"`
	Literal          string     `json:"literal"`
	Setup            *string    `json:"setup"`
	Dialogue         *string    `json:"dialogue"`
	Cards            *string    `json:"cards"`
	Replace          *bool      `json:"replace"`
}

func readVerdict(raw string, turns int) (verdict, error) {
	var report reviewReport
	if err := json.Unmarshal([]byte(raw), &report, json.RejectUnknownMembers(true)); err != nil {
		return verdict{}, fmt.Errorf("invalid review: %w", err)
	}
	if strings.TrimSpace(report.Literal) == "" || report.Setup == nil || report.Dialogue == nil || report.Cards == nil || report.Replace == nil {
		return verdict{}, errors.New("incomplete review")
	}
	if report.CategoryConflict == nil || report.QuotedAudience == nil || len(report.Participants) == 0 {
		return verdict{}, errors.New("missing participant audit")
	}
	for _, person := range report.Participants {
		if strings.TrimSpace(person) == "" {
			return verdict{}, errors.New("empty participant")
		}
	}
	if len(report.Listeners) != turns {
		return verdict{}, errors.New("incomplete listener audit")
	}
	var findings []string
	for i, listeners := range report.Listeners {
		if len(listeners) == 0 {
			return verdict{}, errors.New("missing listener")
		}
		for _, listener := range listeners {
			if strings.TrimSpace(listener) == "" {
				return verdict{}, errors.New("blank listener")
			}
			if !slices.Contains(report.Participants, listener) {
				return verdict{}, errors.New("listener absent from participant audit")
			}
			if listener != listeners[0] {
				findings = append(findings, fmt.Sprintf("%d번째 발화 안에서 말을 건 대상이 달라집니다. 한 사람에게 이어서 말하도록 고치세요.", i+1))
				break
			}
		}
	}
	if len(report.Participants) != 2 {
		findings = append(findings, "두 사람만 서로에게 말하도록 대사를 고치세요. 발화와 청자에서 식별한 역할: "+strings.Join(report.Participants, ", "))
	}
	for _, issue := range []string{*report.CategoryConflict, *report.Setup, *report.Dialogue, *report.Cards} {
		if issue != "" {
			if strings.TrimSpace(issue) == "" {
				return verdict{}, errors.New("blank review finding")
			}
			findings = append(findings, issue)
		}
	}
	v := verdict{Decision: "approve", Review: report, Feedback: strings.Join(findings, "\n")}
	if *report.Replace && len(findings) == 0 {
		return verdict{}, errors.New("replacement requires a reason")
	}
	if len(findings) > 0 {
		v.Decision = "revise"
		if *report.Replace || *report.CategoryConflict != "" {
			v.Decision = "reject"
		}
	}
	return v, nil
}

func reviewInput(ctx context.Context, db, lex *sql.DB, p wire.Practice) (string, error) {
	h, err := database.ExposureHistory(ctx, db, p.Lang)
	if err != nil {
		return "", err
	}
	return reviewPrompt(ctx, lex, p, h.RecentSituations)
}

func ReviewImport(ctx context.Context, db, lex *sql.DB, p wire.Practice, generate Generate) error {
	prompt, err := reviewInput(ctx, db, lex, p)
	if err != nil {
		return err
	}
	raw, err := generate(ctx, prompt)
	if err != nil {
		return fmt.Errorf("review import: %w", err)
	}
	v, err := readVerdict(raw, len(p.Lines))
	if err != nil {
		return err
	}
	if v.Decision != "approve" {
		return fmt.Errorf("review rejected import: %s", v.Feedback)
	}
	return nil
}

// A job contains the entire draft or the feedback needed to repair it.
// Persist the next action before spending another model call.
type job struct {
	Day           string `json:"day"`
	Slot          int    `json:"slot"`
	ID            string
	CreatedAt     int64
	Assignment    Assignment
	Draft         *Content
	Feedback      string
	Revised       bool `json:"Revised,omitempty"` // previously stored single revision
	Edits         int  `json:"edits,omitempty"`
	Repaired      bool // repair of the data contract or dictionary references
	InvalidReview bool
}

func (j job) encode() (string, error) {
	data, err := json.Marshal(j)
	return string(data), err
}

func (s StockSource) call(ctx context.Context, day, role, prompt string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if s.now().Format(time.DateOnly) != day {
		return "", errDayEnded
	}
	if s.BeforeCall != nil {
		if err := s.BeforeCall(ctx, day); err != nil {
			return "", err
		}
	}
	raw, err := s.Request(ctx, prompt)
	if err != nil {
		return "", fmt.Errorf("%s: %w", role, err)
	}
	return raw, nil
}

func (s StockSource) work(ctx context.Context, db, lex *sql.DB, lang, owner string, j job, payload string) (bool, error) {
	checkpoint := func() error {
		next, err := j.encode()
		if err != nil {
			return err
		}
		if err = database.ReplaceReview(ctx, db, lang, owner, payload, next); err != nil {
			return err
		}
		payload = next
		return nil
	}
	finish := func(p *wire.Practice) (bool, error) {
		if s.now().Format(time.DateOnly) != j.Day {
			return false, errDayEnded
		}
		var scene string
		if p != nil {
			data, err := json.Marshal(map[string]string{"practiceId": p.ID, "category": p.Category, "publishedTitle": p.Title, "publishedSituation": p.Situation})
			if err != nil {
				return false, err
			}
			scene = string(data)
		}
		// If this attempt fails, atomically stage a fresh job with only the
		// failed premise and the reason. Never pass the discarded draft as an edit.
		next := job{ID: rand.Text(), CreatedAt: s.now().UnixMilli(), Day: j.Day, Slot: j.Slot, Assignment: j.Assignment}
		next.Feedback = "Choose a different premise and conversational goal in the assigned category."
		if j.Draft != nil {
			next.Feedback += " Discarded premise: " + j.Draft.Situation
		}
		if j.Feedback != "" {
			next.Feedback += " Issue: " + j.Feedback
		}
		replacement, err := next.encode()
		if err != nil {
			return false, err
		}
		return database.FinishSlot(ctx, db, lang, j.Day, owner, payload, j.Slot, p, scene, replacement)
	}
	if payload == "" {
		if err := checkpoint(); err != nil {
			return false, err
		}
	}
	for {
		if s.now().Format(time.DateOnly) != j.Day {
			return false, errDayEnded
		}
		if j.Draft == nil || j.Feedback != "" {
			prompt, err := productionPrompt(lang, j.Assignment, j.Draft, j.Feedback)
			if err != nil {
				return false, err
			}
			raw, err := s.call(ctx, j.Day, "producer", prompt)
			if err != nil {
				return false, err
			}
			if err = database.RecordStage(ctx, db, lang, j.ID, "producer", raw); err != nil {
				return false, err
			}
			var draft Content
			if err = json.Unmarshal([]byte(raw), &draft, json.RejectUnknownMembers(true)); err != nil {
				if j.Repaired {
					return finish(nil)
				}
				j.Repaired = true
				// A malformed edit did not replace the draft. Carry its original
				// corrections across the format retry, including after restart.
				j.Feedback = strings.TrimSpace(j.Feedback + "\nReturn one complete JSON dialogue matching the contract. " + err.Error())
				if err = checkpoint(); err != nil {
					return false, err
				}
				continue
			}
			j.Draft = &draft
			j.Feedback = ""
			if err = checkpoint(); err != nil {
				return false, err
			}
		}
		p, err := j.Draft.practice(ctx, lex, lang, j.ID, j.CreatedAt, j.Assignment.Category)
		if err != nil {
			var defect *ContentError
			if !errors.As(err, &defect) {
				return false, err
			}
			if j.Repaired {
				j.Feedback = err.Error()
				return finish(nil)
			}
			j.Repaired = true
			j.Feedback = err.Error()
		} else {
			prompt, err := reviewInput(ctx, db, lex, p)
			if err != nil {
				return false, err
			}
			raw, err := s.call(ctx, j.Day, "reviewer", prompt)
			if err != nil {
				return false, err
			}
			decision, reviewErr := readVerdict(raw, len(p.Lines))
			var record any = decision
			if reviewErr != nil {
				record = map[string]string{"invalidResponse": raw}
			}
			data, err := json.Marshal(record)
			if err != nil {
				return false, err
			}
			if err = database.RecordStage(ctx, db, lang, j.ID, "reviewer", string(data)); err != nil {
				return false, err
			}
			if reviewErr != nil {
				// A broken response is not a rejection. Preserve this draft for
				// one new session, then try a different manuscript.
				if j.InvalidReview {
					return finish(nil)
				}
				j.InvalidReview = true
				if err := checkpoint(); err != nil {
					return false, errors.Join(reviewErr, err)
				}
				continue
			}
			switch decision.Decision {
			case "approve":
				return finish(&p)
			case "reject":
				j.Feedback = decision.Feedback
				return finish(nil)
			case "revise":
				j.Feedback = decision.Feedback
				if j.Edits >= 2 {
					return finish(nil)
				}
				j.Edits++
			}
		}
		if err := checkpoint(); err != nil {
			return false, err
		}
	}
}

var errDayEnded = errors.New("local date changed during generation")

// Daily freezes the day's assignments once, including a zero allotment.
// A new date abandons any unfinished slots. Opening content later in the
// day does not expand the plan.
func (s StockSource) Daily(ctx context.Context, db, lex *sql.DB, lang string) error {
	return s.DailyForDay(ctx, db, lex, lang, s.now().Format(time.DateOnly))
}

// DailyForDay keeps the caller's quota check and the generation loop on the
// same date even if midnight passes while opening the dictionary.
func (s StockSource) DailyForDay(ctx context.Context, db, lex *sql.DB, lang, day string) (err error) {
	if lang != "en" && lang != "ja" {
		return errors.New("expected en or ja")
	}
	if s.now().Format(time.DateOnly) != day {
		return errDayEnded
	}
	owner := rand.Text()
	failed := 0
	defer func() { err = errors.Join(err, database.ReleaseGeneration(ctx, db, lang, owner)) }()
	for s.now().Format(time.DateOnly) == day {
		if err := database.AcquireGeneration(ctx, db, lang, owner); err != nil {
			return err
		}
		plan, err := database.DailyPlan(ctx, db, lang, day)
		if err != nil {
			return err
		}
		if plan == nil {
			quota, err := database.DailyQuota(ctx, db, lang, day)
			if err != nil {
				return err
			}
			var rows []string
			if quota > 0 {
				if lex == nil {
					return errors.New("daily demand changed while opening dictionary")
				}
				assignments, err := planLessons(ctx, db, lex, lang, quota)
				if err != nil {
					return err
				}
				for _, a := range assignments {
					row, err := json.Marshal(a)
					if err != nil {
						return err
					}
					rows = append(rows, string(row))
				}
			}
			plan, err = database.StartDay(ctx, db, lang, day, owner, rows)
			if err != nil {
				return err
			}
		}
		remaining := len(plan.Assignments) - plan.Published
		if remaining == 0 {
			return nil
		}
		// An import can temporarily fill the shelf. Keep the original plan
		// and pending work, without spending calls while there is no room.
		unread, err := database.Unread(ctx, db, lang)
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
		payload, err := database.PendingReview(ctx, db, lang)
		if err != nil {
			return err
		}
		var j job
		if payload != "" {
			if err = json.Unmarshal([]byte(payload), &j, json.RejectUnknownMembers(true)); err != nil {
				return err
			}
			if j.Revised {
				j.Edits = 1
				j.Revised = false
			}
			if j.Edits < 0 || j.Edits > 2 {
				return errors.New("invalid editorial revision count")
			}
			if j.ID == "" || j.CreatedAt <= 0 || j.Day != day || j.Slot != plan.Published {
				return errors.New("pending lesson does not match daily plan")
			}
		} else {
			j = job{ID: rand.Text(), CreatedAt: s.now().UnixMilli(), Day: day, Slot: plan.Published}
			if err = json.Unmarshal([]byte(plan.Assignments[plan.Published]), &j.Assignment); err != nil {
				return err
			}
			// Include earlier publications from this same day in the writer's context.
			h, err := database.ExposureHistory(ctx, db, lang)
			if err != nil {
				return err
			}
			j.Assignment.StockLemmas = h.StockLemmas[:min(20, len(h.StockLemmas))]
			j.Assignment.RecentSituations = h.RecentSituations[:min(12, len(h.RecentSituations))]
			j.Assignment.RecentOpenings = h.RecentOpenings
			if plan.Failures > 0 {
				j.Feedback = "The previous attempt was not published. Choose a different premise and conversational goal within this category."
			}
		}
		published, err := s.work(ctx, db, lex, lang, owner, j, payload)
		if errors.Is(err, errDayEnded) {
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
