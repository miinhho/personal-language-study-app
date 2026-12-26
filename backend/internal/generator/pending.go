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
	nearby   []string // computed again on resume against current history
	RunID    string
	Scenes   []sceneBrief
	Version  int
	Count    int
	Raw      string
	Target   *reviewTarget
	Interest string
	Unread   map[string]int
	Seen     map[string]bool
	Deferred map[string]int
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

func (s StockSource) prepare(ctx context.Context, db *sql.DB, lang, owner string, request plan, n int, feedback error) (pendingGroup, string, error) {
	var group pendingGroup
	payload, err := database.PendingReview(ctx, db, lang)
	if err != nil {
		return group, "", err
	}
	if s.BeforeGroup != nil {
		calls := 3
		if payload == "" {
			calls++
			if s.Planned {
				calls++
			}
		}
		if err := s.BeforeGroup(calls); err != nil {
			return group, "", err
		}
	}
	if payload != "" {
		if err := json.Unmarshal([]byte(payload), &group, json.RejectUnknownMembers(true)); err != nil {
			return group, "", err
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
		return group, payload, nil
	}
	if request.Target != nil {
		n = 1
	}
	group.RunID = rand.Text()
	run := s.session(db, lang, group.RunID)
	var prompt string
	group.Version = 1
	if s.Planned {
		group.Version = 2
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
	payload = string(encoded)
	return group, payload, database.StageReview(ctx, db, lang, owner, payload)
}

func sameTarget(a, b *reviewTarget) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Sense == b.Sense && a.Lemma == b.Lemma
}
