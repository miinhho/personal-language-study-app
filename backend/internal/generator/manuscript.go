package generator

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/generator/review"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// A manuscript owns one in-flight draft, including its last durable checkpoint.
// The lease and payload protect edits from racing another worker after restart.
type manuscript struct {
	publisher   Publisher
	db, lex     *sql.DB
	lang, owner string
	job         job
	payload     string
}

func (m *manuscript) run(ctx context.Context) (bool, error) {
	if m.payload == "" {
		if err := m.checkpoint(ctx); err != nil {
			return false, err
		}
	}
	j := &m.job
	for {
		if m.publisher.now().Format(time.DateOnly) != j.Day {
			return false, publication.ErrDayEnded
		}
		if j.Draft == nil || j.Feedback != "" {
			raw, err := m.write(ctx)
			if err != nil {
				return false, err
			}
			if !j.acceptDraft(raw) {
				return m.finish(ctx, nil)
			}
			if err := m.checkpoint(ctx); err != nil {
				return false, err
			}
			continue
		}
		p, err := j.Draft.Practice(ctx, m.lex, m.lang, j.ID, j.CreatedAt, j.Assignment.Category)
		if err != nil {
			var defect *lesson.Defect
			if !errors.As(err, &defect) {
				return false, err
			}
			j.Stage = editorial
			j.Feedback = err.Error()
			if j.Repaired {
				return m.finish(ctx, nil)
			}
			j.Repaired = true
			if err := m.checkpoint(ctx); err != nil {
				return false, err
			}
			continue
		}
		// A failed publication transaction leaves the approved draft staged.
		// Revalidate against the current dictionary without buying another review.
		if j.Stage == approved {
			return m.finish(ctx, &p)
		}
		verdict, err := m.assess(ctx, p)
		if err != nil {
			var invalid *review.InvalidReport
			if !errors.As(err, &invalid) {
				return false, err
			}
			// An invalid report is not a rejection. Request a new review of
			// this exact draft once, without spending an editorial revision.
			if j.InvalidReview {
				return m.finish(ctx, nil)
			}
			j.InvalidReview = true
			if err := m.checkpoint(ctx); err != nil {
				return false, errors.Join(invalid, err)
			}
			continue
		}

		if verdict.Decision == review.Approve {
			if j.Stage == transcript {
				j.Stage = approved
			} else {
				j.Stage = transcript
			}
			j.InvalidReview = false
			if err := m.checkpoint(ctx); err != nil {
				return false, err
			}
			if j.Stage == approved {
				return m.finish(ctx, &p)
			}
			continue
		}
		j.Stage = editorial
		if verdict.Decision != review.Revise || j.Edits >= 2 {
			j.Feedback = verdict.Feedback
			return m.finish(ctx, nil)
		}
		if !j.recordReview(p, verdict) {
			if err := m.applyLocalEdit(ctx, p, verdict); err != nil {
				return false, err
			}
		}
		j.Edits++
		if err := m.checkpoint(ctx); err != nil {
			return false, err
		}
	}
}

// The next checkpoint queues either the corrected draft for independent
// review or the original draft and all findings for the editor.
func (m *manuscript) applyLocalEdit(ctx context.Context, p wire.Practice, v review.Verdict) error {
	draft, ok := v.LocalEdit(p)
	if !ok {
		return nil
	}
	j := &m.job
	if _, err := draft.Practice(ctx, m.lex, m.lang, j.ID, j.CreatedAt, j.Assignment.Category); err != nil {
		var defect *lesson.Defect
		if errors.As(err, &defect) {
			return nil
		}
		return err
	}
	j.Draft = &draft
	j.Feedback = ""
	j.InvalidReview = false
	return nil
}

func (m *manuscript) write(ctx context.Context) (string, error) {
	prompt, err := m.job.prompt(m.lang)
	if err != nil {
		return "", err
	}
	raw, err := m.publisher.call(ctx, m.job.Day, "producer", prompt)
	if err != nil {
		return "", err
	}
	return raw, publication.RecordStage(ctx, m.db, m.lang, m.job.ID, "producer", raw)
}

func (m *manuscript) assess(ctx context.Context, p wire.Practice) (review.Verdict, error) {
	if m.job.Stage == transcript {
		return m.assessTranscript(ctx, p)
	}
	prompt, err := review.Prompt(ctx, m.db, m.lex, p)
	if err != nil {
		return review.Verdict{}, err
	}
	raw, err := m.publisher.call(ctx, m.job.Day, "reviewer", prompt)
	if err != nil {
		return review.Verdict{}, err
	}
	verdict, parseErr := review.Parse(ctx, m.lex, p, raw)
	var record any = verdict
	if parseErr != nil {
		var invalid *review.InvalidReport
		if !errors.As(parseErr, &invalid) {
			return review.Verdict{}, parseErr
		}
		record = map[string]string{"invalidResponse": raw, "reason": parseErr.Error()}
	}
	data, err := json.Marshal(record)
	if err != nil {
		return review.Verdict{}, err
	}
	if err = publication.RecordStage(ctx, m.db, m.lang, m.job.ID, "reviewer", string(data)); err != nil {
		return review.Verdict{}, err
	}
	if parseErr != nil {
		return review.Verdict{}, parseErr
	}
	return verdict, nil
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

func (m *manuscript) finish(ctx context.Context, p *wire.Practice) (bool, error) {
	j := m.job
	if m.publisher.now().Format(time.DateOnly) != j.Day {
		return false, publication.ErrDayEnded
	}
	var scene string
	if p != nil {
		data, err := json.Marshal(map[string]string{"practiceId": p.ID, "category": p.Category, "publishedTitle": p.Title, "publishedSituation": p.Situation})
		if err != nil {
			return false, err
		}
		scene = string(data)
	}
	replacement, err := j.replacement(m.publisher.now())
	if err != nil {
		return false, err
	}
	return publication.FinishSlot(ctx, m.db, m.lang, j.Day, m.owner, m.payload, j.Slot, p, scene, replacement, m.publisher.now)
}

func (m *manuscript) assessTranscript(ctx context.Context, p wire.Practice) (review.Verdict, error) {
	raw, err := m.publisher.call(ctx, m.job.Day, "coherence", review.Transcript(p.Lines))
	if err != nil {
		return review.Verdict{}, err
	}
	report, parseErr := review.CheckTranscript(raw, len(p.Lines))
	decision := review.Approve
	var entry any
	if parseErr != nil {
		entry = map[string]string{"invalidResponse": raw, "reason": parseErr.Error()}
	} else {
		if *report.Gap != "" {
			decision = review.Revise
		}
		entry = map[string]any{"decision": decision, "report": report}
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return review.Verdict{}, err
	}
	if err := publication.RecordStage(ctx, m.db, m.lang, m.job.ID, "coherence", string(data)); err != nil {
		return review.Verdict{}, err
	}
	if parseErr != nil {
		return review.Verdict{}, parseErr
	}
	return review.Verdict{Decision: decision, Feedback: *report.Gap}, nil
}
