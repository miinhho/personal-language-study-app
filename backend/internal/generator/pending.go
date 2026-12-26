package generator

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

// Keep the original task constraints across restarts. Recent scenes, however,
// are read again so editorial review sees the latest published inventory.
type pendingGroup struct {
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
	return plan{stockSenses: current.stockSenses, Target: g.Target, Interest: g.Interest, UnreadByCategory: g.Unread, seen: g.Seen,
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
		}
		if err := s.BeforeGroup(calls); err != nil {
			return group, "", err
		}
	}
	if payload != "" {
		if err := json.Unmarshal([]byte(payload), &group, json.RejectUnknownMembers(true)); err != nil {
			return group, "", err
		}
		if group.Version != 1 || group.Count < 1 || group.Count > 5 || (group.Target != nil && group.Count != 1) {
			return group, "", errors.New("invalid staged review group")
		}
		return group, payload, nil
	}
	if request.Target != nil {
		n = 1
	}
	prompt, err := request.prompt(lang, n)
	if err != nil {
		return group, "", err
	}
	raw, err := s.Request(ctx, repairPrompt(prompt, feedback))
	if err != nil {
		return group, "", err
	}
	group = pendingGroup{Version: 1, Count: n, Raw: raw, Target: request.Target, Interest: request.Interest,
		Unread: request.UnreadByCategory, Seen: request.seen, Deferred: request.deferred}
	encoded, err := json.Marshal(group)
	if err != nil {
		return group, "", err
	}
	payload = string(encoded)
	return group, payload, database.StageReview(ctx, db, lang, owner, payload)
}

func sameTarget(a, b *reviewTarget) bool {
	return a != nil && b != nil && a.Sense == b.Sense && a.Lemma == b.Lemma
}
