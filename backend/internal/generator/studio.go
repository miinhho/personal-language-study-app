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
type StockSource struct{ Request Generate }

type verdict struct {
	Decision string `json:"decision"`
	Feedback string `json:"feedback"`
}

func readVerdict(raw string) (verdict, error) {
	var record struct {
		Decision string  `json:"decision"`
		Feedback *string `json:"feedback"`
	}
	var v verdict
	if err := json.Unmarshal([]byte(raw), &record, json.RejectUnknownMembers(true)); err != nil {
		return v, fmt.Errorf("invalid review: %w", err)
	}
	if record.Feedback == nil {
		return v, errors.New("review missing feedback field")
	}
	v = verdict{record.Decision, *record.Feedback}
	switch v.Decision {
	case "approve":
		if v.Feedback == "" {
			return v, nil
		}
	case "revise", "reject":
		if contentKorean(v.Feedback) {
			return v, nil
		}
	}
	return v, errors.New("expected approve without concerns or revise/reject with Korean feedback")
}

func reviewInput(ctx context.Context, db, lex *sql.DB, p wire.Practice) (string, error) {
	h, err := database.HistoryForGeneration(ctx, db, p.Lang, time.Now().UnixMilli())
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
	v, err := readVerdict(raw)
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
	ID            string
	CreatedAt     int64
	Assignment    Assignment
	Draft         *Content
	Feedback      string
	Revised       bool
	InvalidReview bool
}

func (j job) encode() (string, error) {
	data, err := json.Marshal(j)
	return string(data), err
}

func (s StockSource) call(ctx context.Context, db *sql.DB, lang, id, role, prompt string) (string, error) {
	raw, err := s.Request(ctx, prompt)
	if err != nil {
		return "", fmt.Errorf("%s: %w", role, err)
	}
	return raw, database.RecordStage(ctx, db, lang, id, role, raw)
}

func (j job) stillNeeded(ctx context.Context, db *sql.DB, lang string) (bool, error) {
	if j.Assignment.Sense == "" {
		return true, nil
	}
	h, err := database.HistoryForGeneration(ctx, db, lang, time.Now().UnixMilli())
	if err != nil {
		return false, err
	}
	for _, r := range h.Reviews {
		if r.Sense == j.Assignment.Sense {
			return planReviewUncovered(r), nil
		}
	}
	return false, nil
}

func (s StockSource) work(ctx context.Context, db, lex *sql.DB, lang, owner string, target int, j job, payload string) (bool, error) {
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
	discard := func() (bool, error) {
		_, err := database.FinishReview(ctx, db, lang, owner, payload, nil, target)
		return false, err
	}
	if payload == "" {
		if err := checkpoint(); err != nil {
			return false, err
		}
	} else if ok, err := j.stillNeeded(ctx, db, lang); err != nil {
		return false, err
	} else if !ok {
		return discard()
	}

	for {
		if j.Draft == nil || j.Feedback != "" {
			prompt, err := productionPrompt(lang, j.Assignment, j.Draft, j.Feedback)
			if err != nil {
				return false, err
			}
			raw, err := s.call(ctx, db, lang, j.ID, "producer", prompt)
			if err != nil {
				return false, err
			}
			var draft Content
			if err = json.Unmarshal([]byte(raw), &draft, json.RejectUnknownMembers(true)); err != nil {
				if j.Revised {
					return discard()
				}
				j.Revised = true
				j.Feedback = "Return one complete JSON dialogue matching the contract. " + err.Error()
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
		p, err := j.Draft.practice(ctx, lex, lang, j.ID, j.CreatedAt, j.Assignment.Category, j.Assignment.Sense)
		if err != nil {
			var defect *ContentError
			if !errors.As(err, &defect) {
				return false, err
			}
			if j.Revised {
				return discard()
			}
			j.Feedback = err.Error()
		} else {
			prompt, err := reviewInput(ctx, db, lex, p)
			if err != nil {
				return false, err
			}
			raw, err := s.call(ctx, db, lang, j.ID, "reviewer", prompt)
			if err != nil {
				return false, err
			}
			decision, err := readVerdict(raw)
			if err != nil {
				// A broken response is not a rejection. Preserve this draft for
				// one new session, then release the slot rather than starving stock.
				if j.InvalidReview {
					return discard()
				}
				j.InvalidReview = true
				return false, errors.Join(err, checkpoint())
			}
			switch decision.Decision {
			case "approve":
				if ok, err := j.stillNeeded(ctx, db, lang); err != nil {
					return false, err
				} else if !ok {
					return discard()
				}
				scene, err := publication(p, j.Assignment.Sense)
				if err != nil {
					return false, err
				}
				saved, err := database.FinishReviewWithScenes(ctx, db, lang, owner, payload, []wire.Practice{p}, target, j.ID, map[string]string{p.ID: scene})
				return len(saved) > 0, err
			case "reject":
				return discard()
			case "revise":
				if j.Revised {
					return discard()
				}
				j.Feedback = decision.Feedback
			}
		}
		j.Revised = true
		if err := checkpoint(); err != nil {
			return false, err
		}
	}
}

func publication(p wire.Practice, target string) (string, error) {
	var focus []string
	for _, line := range p.Lines {
		if line.Mine {
			for _, u := range line.Uses {
				if (target == "" || u.Sense == target) && !slices.Contains(focus, u.Sense) {
					focus = append(focus, u.Sense)
				}
			}
		}
	}
	data, err := json.Marshal(map[string]any{"practiceId": p.ID, "sense": target, "focusSenses": focus, "category": p.Category, "publishedTitle": p.Title, "publishedSituation": p.Situation})
	return string(data), err
}

func (s StockSource) Refill(ctx context.Context, db, lex *sql.DB, lang string, target, batch int) error {
	return s.fill(ctx, db, lex, lang, target, batch, false)
}
func (s StockSource) RefillPriority(ctx context.Context, db, lex *sql.DB, lang string, target int) error {
	return s.fill(ctx, db, lex, lang, target, 1, true)
}

func (s StockSource) fill(ctx context.Context, db, lex *sql.DB, lang string, target, batch int, priority bool) (err error) {
	if (lang != "en" && lang != "ja") || target < 1 || target > 50 || batch < 1 || batch > 5 {
		return errors.New("expected en or ja, target 1-50 and batch 1-5")
	}
	stock, err := database.Unread(ctx, db, lang)
	if err != nil || stock >= target {
		return err
	}
	if s.Request == nil {
		return errors.New("generation source is missing")
	}
	owner := rand.Text()
	defer func() { err = errors.Join(err, database.ReleaseGeneration(ctx, db, lang, owner)) }()
	var queue []Assignment
	var deferReview bool
	// Allow replacements for rejected or duplicate content, but never let a
	// failing provider spin indefinitely, even in unmetered manual mode.
	for attempts := target - stock + 2; attempts > 0; attempts-- {
		needed, err := database.ReserveGeneration(ctx, db, lang, owner, target)
		if err != nil || !needed {
			return err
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
			if j.ID == "" || j.CreatedAt <= 0 {
				return errors.New("invalid pending lesson")
			}
		} else {
			if len(queue) == 0 {
				stock, err = database.Unread(ctx, db, lang)
				if err != nil || stock >= target {
					return err
				}
				if deferReview {
					if priority {
						return errors.New("priority assignment not published")
					}
					var a Assignment
					a, err = generalLesson(ctx, db, lex, lang)
					queue = []Assignment{a}
				} else {
					queue, err = planLessons(ctx, db, lex, lang, min(batch, target-stock), priority)
				}
				if err != nil || len(queue) == 0 {
					return err
				}
			}
			j = job{ID: rand.Text(), CreatedAt: time.Now().UnixMilli(), Assignment: queue[0]}
			queue = queue[1:]
		}
		saved, err := s.work(ctx, db, lex, lang, owner, target, j, payload)
		if err != nil {
			return err
		}
		if saved && priority {
			return nil
		}
		if !saved && j.Assignment.Sense != "" {
			deferReview = true
		}
	}
	stock, err = database.Unread(ctx, db, lang)
	if err != nil || stock >= target {
		return err
	}
	return fmt.Errorf("generation budget exhausted with %d unread of %d requested", stock, target)
}
