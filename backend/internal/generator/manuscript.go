package generator

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/generator/author"
	"github.com/miinhho/personal-language-study-app/backend/internal/generator/review"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/metrics"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/study"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// A manuscript owns one in-flight draft, including its last durable checkpoint.
// The lease and payload protect edits from racing another worker after restart.
type manuscript struct {
	publisher   Publisher
	trace       *metrics.Trace
	db, lex     *sql.DB
	lang, owner string
	job         job
	payload     string
	limit       int
}

const maxManuscriptCalls = 3

// Reserving an attempt and advancing the durable counter must succeed
// together. A crash before a response cannot replenish either budget.
func (m *manuscript) call(ctx context.Context, role, prompt string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	next := m.job
	if m.publisher.now().Format(time.DateOnly) != next.Day {
		return "", publication.ErrDayEnded
	}
	limit := m.limit
	if next.Draft == nil {
		limit-- // leave one call for review
	}
	next.Calls++
	payload, err := next.encode()
	if err != nil {
		return "", err
	}
	if err = publication.ChargeReview(ctx, m.db, m.lang, next.Day, m.owner, m.payload, payload, limit); err != nil {
		return "", err
	}
	m.job, m.payload = next, payload
	if m.publisher.now().Format(time.DateOnly) != next.Day {
		return "", publication.ErrDayEnded
	}
	raw, err := publication.Request(ctx, m.db, m.lang, m.job.ID, role, prompt, m.publisher.Request)
	if err != nil {
		return "", fmt.Errorf("%w (%s, attempt %d): %w", ErrProvider, role, next.Calls, err)
	}
	return raw, nil
}

func (m *manuscript) run(ctx context.Context) error {
	j := &m.job
	// A provider outage or crash may have consumed the last attempt.
	// Only an already approved draft can still be published without a call.
	if !j.Approved && (j.Calls >= maxManuscriptCalls || (j.Draft == nil && j.Calls >= maxManuscriptCalls-1)) {
		return m.finish(ctx, nil)
	}
	if j.Draft == nil {
		draft, err := m.write(ctx)
		if err != nil {
			return err
		}
		if draft == nil {
			m.trace.Invalid++
			j.Feedback = "Return one complete JSON dialogue with 2–8 turns."
			return m.finish(ctx, nil)
		}
		j.Draft = draft
		j.Feedback = ""
		if err := m.checkpoint(ctx); err != nil {
			return err
		}
	}
	// The daily plan owns the category. The editor judges whether the
	// conversation fits it, including drafts resumed from older checkpoints.
	if !j.Approved {
		j.Draft.Category = j.Assignment.Category
	}
	original, defects, err := m.validate(ctx, *j.Draft)
	if err != nil {
		return err
	}
	// An outbox failure leaves exactly the final version staged. Never buy
	// another review or silently substitute the writer's original.
	if j.Approved {
		if defects != "" {
			return fmt.Errorf("approved lesson no longer valid: %s", defects)
		}
		return m.finish(ctx, &original)
	}
	for j.Calls < maxManuscriptCalls {
		prompt, err := review.Prompt(ctx, m.db, m.lex, m.lang, j.Assignment.Category, *j.Draft, defects, j.FailedEdit, original.Lines)
		if err != nil {
			return err
		}
		editor := review.WithInput(ctx, review.Input{Lang: m.lang, Draft: *j.Draft})
		raw, err := m.call(editor, "reviewer", prompt)
		if err != nil {
			return err
		}
		if len(raw) > publication.MaxStageBytes {
			m.trace.Invalid++
			if err := m.record(ctx, "reviewer", raw); err != nil {
				return err
			}
			continue
		}
		v, final, err := m.assess(ctx, raw, original, defects)
		if err != nil {
			return err
		}
		switch v.Decision {
		case review.Reject:
			m.trace.Rejected = true
			j.Feedback = v.Reason
			return m.finish(ctx, nil)
		case review.Correct:
			j.Draft = v.Draft
		case review.Approve:
		default:
			m.trace.Invalid++
			// Preserve the original draft and distinguish errors in discarded edits.
			if j.Calls < maxManuscriptCalls {
				j.FailedEdit = v.Reason
				if err := m.checkpoint(ctx); err != nil {
					return err
				}
			}
			continue
		}
		j.Approved = true
		j.FailedEdit = ""
		if err := m.checkpoint(ctx); err != nil {
			return err
		}
		return m.finish(ctx, &final)
	}
	return m.finish(ctx, nil)
}

// An empty verdict marks an invalid report. Storage and dictionary errors
// stop this pass, leaving the checkpoint intact.
func (m *manuscript) assess(ctx context.Context, raw string, original wire.Practice, defects string) (review.Verdict, wire.Practice, error) {
	var err error
	v, parseErr := review.Resolve(ctx, m.lex, m.lang, *m.job.Draft, raw)
	var defect *lesson.Defect
	if parseErr != nil && !errors.As(parseErr, &defect) {
		return review.Verdict{}, wire.Practice{}, parseErr
	}
	final := original
	if parseErr == nil && v.Decision == review.Correct {
		final, defects, err = m.validate(ctx, *v.Draft)
		if err != nil {
			return review.Verdict{}, wire.Practice{}, err
		}
	}
	if parseErr != nil || (v.Decision != review.Reject && defects != "") {
		reason := defects
		if parseErr != nil {
			reason = parseErr.Error()
		}
		record, err := json.Marshal(map[string]string{"invalidResponse": raw, "reason": reason})
		if err != nil {
			return review.Verdict{}, wire.Practice{}, err
		}
		if err := m.record(ctx, "reviewer", string(record)); err != nil {
			return review.Verdict{}, wire.Practice{}, err
		}
		return review.Verdict{Reason: reason}, wire.Practice{}, nil
	}
	return v, final, m.record(ctx, "reviewer", raw)
}

func (m *manuscript) write(ctx context.Context) (*lesson.Draft, error) {
	j := m.job
	prompt, err := author.Write(m.lang, j.Assignment, j.Feedback)
	if err != nil {
		return nil, err
	}
	raw, err := m.call(ctx, "producer", prompt)
	if err != nil {
		return nil, err
	}
	if err := m.record(ctx, "producer", raw); err != nil {
		return nil, err
	}
	var draft lesson.Draft
	if len(raw) > publication.MaxStageBytes || json.Unmarshal([]byte(raw), &draft) != nil || len(draft.Lines) < 2 || len(draft.Lines) > 8 {
		return nil, nil
	}
	return &draft, nil
}

func (m *manuscript) record(ctx context.Context, stage, output string) error {
	return publication.RecordStage(ctx, m.db, m.lang, m.job.ID, stage, output)
}

// Only content defects are actionable by the editor. An unavailable
// dictionary must leave the draft pending.
func (m *manuscript) validate(ctx context.Context, draft lesson.Draft) (wire.Practice, string, error) {
	j := m.job
	build := draft.Practice
	if j.Approved {
		// Retry the original approved version without another model call.
		build = draft.ExistingPractice
	}
	p, err := build(ctx, m.lex, m.lang, j.ID, j.CreatedAt, j.Assignment.Category)
	var defect *lesson.Defect
	if errors.As(err, &defect) {
		return p, err.Error(), nil
	}
	return p, "", err
}

func (m *manuscript) checkpoint(ctx context.Context) error {
	next, err := m.job.encode()
	if err != nil {
		return err
	}
	if err = publication.ReplaceReview(ctx, m.db, m.lang, m.owner, m.payload, next); err != nil {
		return err
	}
	m.payload = next
	return nil
}

func (m *manuscript) finish(ctx context.Context, p *wire.Practice) error {
	j := m.job
	if m.publisher.now().Format(time.DateOnly) != j.Day {
		return publication.ErrDayEnded
	}
	var scene string
	if p != nil {
		data, err := json.Marshal(map[string]string{"practiceId": p.ID, "category": p.Category, "publishedTitle": p.Title, "publishedSituation": p.Situation})
		if err != nil {
			return err
		}
		scene = string(data)
		p.Study, err = study.Build(ctx, m.lex, *p)
		if err != nil {
			return err
		}
	}
	replacement, err := j.deferredAssignment()
	if err != nil {
		return err
	}
	published, err := publication.FinishSlot(ctx, m.db, m.lang, j.Day, m.owner, m.payload, j.Slot, p, scene, replacement, m.publisher.now)
	if err == nil {
		m.trace.Published = published
	}
	if err == nil && !published {
		slog.Warn("manuscript not published", "language", m.lang, "day", j.Day, "id", j.ID, "calls", j.Calls, "assignmentExhausted", j.Replacement)
	}
	return err
}
