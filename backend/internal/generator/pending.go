package generator

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json/v2"
	"errors"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

// Keep the original task constraints across restarts. Recent scenes, however,
// are read again so editorial review sees the latest published inventory.
type pendingGroup struct {
	ParentRunID string                    `json:",omitempty"`
	Revisions   map[string]*draftRevision `json:",omitempty"`
	Rewritten   bool                      `json:",omitempty"`
	nearby      []string                  // computed again on resume against current history
	RunID       string
	Scenes      []sceneBrief
	Version     int
	Count       int
	Raw         string
	Target      *reviewTarget
	Interest    string
	Unread      map[string]int
	Seen        map[string]bool
	Deferred    map[string]int
}

func (g pendingGroup) needsRewrite() bool {
	return len(g.Revisions) > 0 && !g.Rewritten
}

func (g pendingGroup) restore(current plan) plan {
	var labels []string
	if g.Version == 2 {
		for _, scene := range g.Scenes {
			labels = append(labels, scene.Category)
		}
	}
	return plan{assignedLabels: labels, Curriculum: current.Curriculum, PriorScenes: current.PriorScenes, stockSenses: current.stockSenses, Target: g.Target, Interest: g.Interest, UnreadByCategory: g.Unread, seen: g.Seen,
		deferred: g.Deferred, RecentByCategory: current.RecentByCategory}
}

func (s StockSource) prepare(ctx context.Context, db, lex *sql.DB, lang, owner string, request plan, n int, feedback error) (pendingGroup, string, error) {
	var group pendingGroup
	payload, err := database.PendingReview(ctx, db, lang)
	if err != nil {
		return group, "", err
	}
	if payload != "" {
		if err := json.Unmarshal([]byte(payload), &group, json.RejectUnknownMembers(true)); err != nil {
			return group, "", err
		}
		if group.Version == 2 && !s.Planned {
			return group, "", errors.New("planned review requires planned generation")
		}
		if group.RunID == "" {
			group.RunID = rand.Text()
		}
		if len(group.Scenes) > 0 && len(group.Scenes) != group.Count {
			return group, "", errors.New("staged scene count mismatch")
		}
		if (group.Version != 1 && group.Version != 2) || (group.Version == 2 && len(group.Scenes) != group.Count) || group.Count < 1 || group.Count > 5 || (group.Target != nil && group.Count != 1) {
			return group, "", errors.New("invalid staged review group")
		}
		if group.needsRewrite() {
			if group.Version != 2 || group.Raw != "" || len(group.Revisions) != group.Count {
				return group, "", errors.New("invalid rewrite group")
			}
			if sameTarget(group.Target, request.Target) {
				if err := group.refreshRevisions(ctx, lex, lang, &request, n); err != nil {
					return group, "", err
				}
			}
			if group.Count == 0 || !sameTarget(group.Target, request.Target) {
				return group, payload, nil
			}
		}
	}
	if s.BeforeGroup != nil {
		calls := 3
		if group.needsRewrite() {
			calls++
		} else if payload == "" {
			calls++
			if s.Planned {
				calls++
			}
		}
		if err := s.BeforeGroup(calls); err != nil {
			return group, "", err
		}
	}
	if payload != "" && !group.needsRewrite() {
		return group, payload, nil
	}
	if request.Target != nil {
		n = 1
	}
	if group.RunID == "" {
		group.RunID = rand.Text()
	}
	run := s.session(db, lang, group.RunID)
	var prompt string
	group.Version = 1
	if s.Planned {
		group.Version = 2
		if group.needsRewrite() {
			n = group.Count
			request.revisions = group.Revisions
			group.Rewritten = true
			feedback = nil
		} else {
			var planning, raw string
			planning, err = scenePrompt(request, lang, n)
			if err != nil {
				return group, "", err
			}
			raw, err = run.ask(ctx, "plan", planningFeedback(planning, feedback))
			if err != nil {
				return group, "", err
			}
			group.Scenes, err = parseScenes(raw, request, n)
			if err != nil {
				return group, "", rejectedDraft(err)
			}
		}
		group.nearby, err = similarGoals(ctx, group.Scenes, request.PriorScenes)
		if err != nil {
			return group, "", err
		}
		prompt, err = request.writingPrompt(lang, group.Scenes, reviewHistory(request, group.Scenes, group.nearby))
	} else {
		prompt, err = request.prompt(lang, n)
	}
	if err != nil {
		return group, "", err
	}
	raw, err := run.ask(ctx, "draft", repairPrompt(prompt, feedback))
	if err != nil {
		return group, "", err
	}
	group.Count, group.Raw, group.Target = n, raw, request.Target
	group.Interest, group.Unread, group.Seen, group.Deferred = request.Interest, request.UnreadByCategory, request.seen, request.deferred
	encoded, err := json.Marshal(group)
	if err != nil {
		return group, "", err
	}
	return group, string(encoded), database.ReplaceReview(ctx, db, lang, owner, payload, string(encoded))
}

func sameTarget(a, b *reviewTarget) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Sense == b.Sense && a.Lemma == b.Lemma
}
