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
	Alternative *sceneBrief               `json:",omitempty"`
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
	// Keep the staged assignment, but compare it with the latest collection
	// and exposure history even when the requested dictionary ID is unchanged.
	target, seen := g.Target, g.Seen
	if target != nil && sameTarget(target, current.Target) {
		copy := *target
		copy.Previous, copy.PriorTasks = current.Target.Previous, current.Target.PriorTasks
		target, seen = &copy, current.seen
	}
	return plan{recentTasks: current.recentTasks, assignedLabels: labels, Curriculum: current.Curriculum, PriorScenes: current.PriorScenes, stockSenses: current.stockSenses, Target: target, Interest: g.Interest, UnreadByCategory: g.Unread, seen: seen,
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
				if err := group.refreshRevisions(ctx, lex, lang, &request, n+1); err != nil {
					return group, "", err
				}
			}
			if group.Count == 0 || !sameTarget(group.Target, request.Target) {
				return group, payload, nil
			}
		}
		// A selected transcript only needs annotation and publication. Its
		// remaining call budget is checked by the annotation stage itself.
		if !group.needsRewrite() && s.Planned {
			approved, err := loadApproval(ctx, db, lang, owner, payload, s.Listen != nil)
			if err != nil {
				return group, "", err
			}
			if approved != nil {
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
		if s.Planned && s.Annotate != nil {
			calls += 2
		}
		if s.Planned && s.Listen != nil {
			calls++
		}
		if err := s.BeforeGroup(calls); err != nil {
			// A five-call window can stage or resume the early review passes.
			// Remaining passes use their own budget checks and checkpoints.
			if !s.Planned || calls <= 5 {
				return group, "", err
			}
			if fallback := s.BeforeGroup(5); fallback != nil {
				return group, "", err
			}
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
			if group.Alternative != nil {
				if request.Target == nil || group.Alternative.Sense != request.Target.Sense || !validCategory(group.Alternative.Category) {
					return group, "", errors.New("invalid alternative for staged review")
				}
				group.Scenes = append(group.Scenes, *group.Alternative)
				group.Alternative = nil
			}
			group.Rewritten = true
			feedback = nil
		} else {
			// Review a bounded pool together. Publication capacity is computed
			// separately from current stock, including after a restart.
			if request.Target == nil && n > 1 {
				n = min(5, n+(n+1)/2)
			}
			var planning, raw string
			planning, err = scenePrompt(request, lang, n)
			if err != nil {
				return group, "", err
			}
			raw, err = run.ask(ctx, "plan", planningFeedback(planning, feedback))
			if err != nil {
				return group, "", err
			}
			group.Scenes, err = request.feasibleOptions(ctx, lex, lang, raw, n)
			if n > 1 && err == nil {
				n = len(group.Scenes)
			}
			if err != nil {
				return group, "", err
			}
		}
		group.nearby, err = similarGoals(ctx, group.Scenes, request.PriorScenes)
		if err != nil {
			return group, "", err
		}
		localization, checkErr := group.localization(ctx, lex, lang, request)
		if checkErr != nil {
			return group, "", checkErr
		}
		if localization != nil {
			prompt, err = localization.prompt()
			run.source.Request = localization.writer(run.source.Request)
		} else {
			var support map[string]senseSupport
			support, err = writerSupport(ctx, lex, lang, group.Scenes)
			if err == nil {
				prompt, err = request.writeSlots(lang, group.Scenes, reviewHistory(request, group.Scenes, group.nearby), n, support)
			}
		}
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
	if len(group.Scenes) > n {
		raw, err = group.selectOption(raw)
		if err != nil {
			// The original reply is preserved in generation_history. No
			// line can be attributed to either option. Stage an empty batch
			// for the first validated assignment so normal review schedules
			// a bounded writer-only retry, including across a restart.
			group.Scenes = group.Scenes[:1]
			group.Alternative = nil
			raw = "[]"
		}
		if request.Target == nil {
			group.Alternative = nil
		}
		group.nearby = nil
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

// Keep the other validated option for a single task-level rewrite. A resume
// at the review stage must see only the selected dialogue and its own plan.
func (g *pendingGroup) selectOption(raw string) (string, error) {
	normalized, chosen, err := selectDialogue(raw, g.Scenes)
	if err != nil {
		return "", err
	}
	original := g.Scenes[0]
	if g.Rewritten {
		g.Revisions = map[string]*draftRevision{g.Scenes[chosen].Category: g.Revisions[original.Category]}
	} else {
		spare := g.Scenes[1-chosen]
		g.Alternative = &spare
	}
	g.Scenes = []sceneBrief{g.Scenes[chosen]}
	return normalized, nil
}
