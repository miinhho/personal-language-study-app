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
	return plan{Curriculum: current.Curriculum, PriorScenes: current.PriorScenes, stockSenses: current.stockSenses, Target: g.Target, Interest: g.Interest, UnreadByCategory: g.Unread, seen: g.Seen,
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
		if group.Version != 1 || group.Count < 1 || group.Count > 5 || (group.Target != nil && group.Count != 1) {
			return group, "", errors.New("invalid staged review group")
		}
		return group, payload, nil
	}
	if request.Target != nil {
		n = 1
	}
	group.RunID = rand.Text()
	run := s.session(db, lang, group.RunID)
	if s.Planned {
		request.PriorScenes = request.PriorScenes[:min(12, len(request.PriorScenes))]
		planning, err := scenePrompt(request, lang, n)
		if err != nil {
			return group, "", err
		}
		raw, err := run.ask(ctx, "plan", planningFeedback(planning, feedback))
		if err != nil {
			return group, "", err
		}
		group.Scenes, err = parseScenes(raw, request, n)
		if err != nil {
			return group, "", rejectedDraft(err)
		}
	}
	prompt, err := request.prompt(lang, n)
	if err != nil {
		return group, "", err
	}
	if len(group.Scenes) > 0 {
		prompt += "\n" + sceneInstructions(group.Scenes)
	}
	raw, err := run.ask(ctx, "draft", repairPrompt(prompt, feedback))
	if err != nil {
		return group, "", err
	}
	group = pendingGroup{RunID: group.RunID, Scenes: group.Scenes, Version: 1, Count: n, Raw: raw, Target: request.Target, Interest: request.Interest,
		Unread: request.UnreadByCategory, Seen: request.seen, Deferred: request.deferred}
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
