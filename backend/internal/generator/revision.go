package generator

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// The editor and lexical reviewer see compacted subsets. Join their decisions
// back to the original task through its immutable practice ID.
type draftRevision struct {
	Suggested *curriculumSense `json:"suggested,omitempty"`
	// A parser failure (e.g. bad offsets) can be solved without changing
	// learner-facing text. A rejected reviewed draft cannot be resubmitted.
	ReconsiderTask bool           `json:"reconsiderTask,omitempty"`
	InvalidDraft   bool           `json:"invalidDraft,omitempty"`
	PreviousLines  jsontext.Value `json:"previousLines,omitempty"`
	Reason         string         `json:"reason"`
}

func (r reviewSession) revise(p wire.Practice, reason string) {
	if r.revisions == nil {
		return
	}
	lines, err := json.Marshal(p.Lines)
	if err != nil || len(lines) > 32000 {
		return
	}
	r.revisions[r.assigned[p.ID].Category] = &draftRevision{PreviousLines: lines, Reason: fmt.Sprintf("%.800s", reason)}
}

func (r reviewSession) reviseScene(p wire.Practice, reason string) {
	r.revise(p, reason)
	if rev := r.revisions[r.assigned[p.ID].Category]; rev != nil {
		rev.ReconsiderTask = true
	}
}

func (r *draftRevision) unchanged(lines []wire.Line) bool {
	if r == nil || r.InvalidDraft {
		return false
	}
	var previous []wire.Line
	if json.Unmarshal(r.PreviousLines, &previous) != nil {
		return false
	}
	return slices.EqualFunc(previous, lines, func(a, b wire.Line) bool {
		if a.Mine != b.Mine || a.Text != b.Text || a.Translation != b.Translation || a.Reading != b.Reading {
			return false
		}
		return slices.EqualFunc(a.Uses, b.Uses, func(x, y wire.Usage) bool {
			x.Start, x.End, y.Start, y.End = 0, 0, 0, 0
			return x == y
		})
	})
}

// Only failed slots receive one rewrite. A fresh identity and a new pending
// payload prevent either a prior verdict or a published sibling from entering
// the next review. Further failures return to normal replacement planning.
func (g pendingGroup) queueRevisions(revisions map[string]*draftRevision, limit int) (string, error) {
	if len(revisions) == 0 || limit <= 0 {
		return "", nil
	}
	next := pendingGroup{RunID: rand.Text(), ParentRunID: g.RunID, Version: 2, Target: g.Target, Revisions: make(map[string]*draftRevision)}
	for _, scene := range g.Scenes {
		if revision := revisions[scene.Category]; revision != nil {
			if revision.ReconsiderTask && g.Target != nil && !g.Rewritten {
				next.Alternative = g.Alternative
			}
			next.Scenes = append(next.Scenes, scene)
			next.Revisions[scene.Category] = revision
			next.Count++
			if next.Count == limit {
				break
			}
		}
	}
	if next.Count == 0 {
		return "", nil
	}
	data, err := json.Marshal(next)
	return string(data), err
}

// A queued assignment may outlive the curriculum window or even a dictionary
// upgrade. Resolve evidence again by exact ID and skip obsolete suggestions.
func (g *pendingGroup) refreshRevisions(ctx context.Context, lex *sql.DB, lang string, p *plan, limit int) error {
	valid := g.Scenes[:0]
	for _, scene := range g.Scenes {
		if g.Revisions[scene.Category] == nil {
			return errors.New("missing revision feedback")
		}
		if p.Target == nil && scene.Sense != "" {
			if p.stockSenses[scene.Sense] || p.deferred[scene.Sense] >= maxTargetFailures {
				continue
			}
			if p.evidence(scene.Sense) == nil {
				hit, err := lessonEvidence(ctx, lex, lang, scene.Sense)
				if errors.Is(err, sql.ErrNoRows) {
					continue
				}
				if err != nil {
					return err
				}
				p.Curriculum.Candidates = append(p.Curriculum.Candidates, hit)
			}
			// A suggested expression may itself be the cause of a rejected
			// exchange. Retain the evidence, but only a review target is mandatory
			// on a rewrite. Publication will reflect the actual annotated senses.
			rev := g.Revisions[scene.Category]
			if len(rev.PreviousLines) > 0 || !rev.InvalidDraft {
				rev.Suggested = p.evidence(scene.Sense)
				scene.Sense = ""
			}
		}
		valid = append(valid, scene)
		if len(valid) == limit {
			break
		}
	}
	g.Scenes = valid
	g.Count = len(valid)
	return nil
}
