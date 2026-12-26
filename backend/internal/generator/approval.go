package generator

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// approvedReview freezes the selected transcript and its publication metadata
// before optional annotation calls. The checkpoint belongs to the exact pending
// payload and disappears with it when the review is finished or replaced.
type approvedReview struct {
	Items     []wire.Practice            `json:"items"`
	Failure   string                     `json:"failure,omitempty"`
	Assigned  map[string]sceneBrief      `json:"assigned"`
	Performed map[string]*performedTask  `json:"performed"`
	Focus     map[string][]string        `json:"focus"`
	Optional  map[string][]spanCandidate `json:"optional"`
	Revisions map[string]*draftRevision  `json:"revisions,omitempty"`
}

// Bump this when source events, display, or review rules make cached decisions
// insufficient for publication. It applies to corrections as well as approvals.
const reviewPolicyVersion = "3"

func reviewPolicyDigest(stage string, data []byte) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s:policy-%s:", stage, reviewPolicyVersion)
	h.Write(data)
	return fmt.Sprintf("%x", h.Sum(nil))
}

func approvalDigest(payload string, listen bool) string {
	return reviewPolicyDigest("approval", []byte(fmt.Sprintf("%t:%s", listen, payload)))
}

func loadApproval(ctx context.Context, db *sql.DB, lang, owner, payload string, listen bool) (*approvedReview, error) {
	if payload == "" {
		return nil, nil
	}
	raw, err := database.ReviewCheckpoint(ctx, db, lang, owner, payload, "approved", approvalDigest(payload, listen))
	if err != nil || raw == "" {
		return nil, err
	}
	var approval approvedReview
	if err := json.Unmarshal([]byte(raw), &approval); err != nil {
		return nil, fmt.Errorf("decode approved review: %w", err)
	}
	if len(approval.Items) == 0 || len(approval.Items) > 5 {
		return nil, errors.New("invalid approved review")
	}
	seen := make(map[string]bool)
	for _, p := range approval.Items {
		_, assigned := approval.Assigned[p.ID]
		if p.ID == "" || seen[p.ID] || (len(approval.Assigned) > 0 && !assigned) || p.Lang != lang {
			return nil, errors.New("invalid approved practice")
		}
		seen[p.ID] = true
	}
	return &approval, nil
}

func (r reviewSession) saveApproval(ctx context.Context, items []wire.Practice, rejected error) error {
	a := approvedReview{Items: items, Assigned: make(map[string]sceneBrief), Performed: make(map[string]*performedTask),
		Focus: make(map[string][]string), Optional: make(map[string][]spanCandidate), Revisions: r.revisions}
	for _, p := range items {
		if scene, ok := r.assigned[p.ID]; ok {
			a.Assigned[p.ID] = scene
		}
		if task, ok := r.performed[p.ID]; ok {
			a.Performed[p.ID] = task
		}
		if focus, ok := r.focus[p.ID]; ok {
			a.Focus[p.ID] = focus
		}
		if options, ok := r.optional[p.ID]; ok {
			a.Optional[p.ID] = options
		}
	}
	if rejected != nil {
		a.Failure = rejected.Error()
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return database.SaveReviewCheckpoint(ctx, r.db, r.lang, r.owner, r.payload, "approved", approvalDigest(r.payload, r.source.Listen != nil), string(raw))
}

func (r *reviewSession) restoreApproval(a *approvedReview) ([]wire.Practice, error) {
	r.assigned, r.performed, r.focus, r.optional, r.revisions = a.Assigned, a.Performed, a.Focus, a.Optional, a.Revisions
	if a.Failure != "" {
		return a.Items, rejectedDraft(errors.New(a.Failure))
	}
	return a.Items, nil
}

// Recheck after a suspension or a slow annotation call. The selected text is
// frozen, but stock and review demand can change independently of it.
func (s StockSource) revalidateApproval(ctx context.Context, db, lex *sql.DB, lang string, p plan, slots int, items []wire.Practice, focus map[string][]string) ([]wire.Practice, error) {
	if len(items) == 0 {
		return items, nil
	}
	current, err := s.refillPlan(ctx, db, lex, lang, time.Now().UnixMilli(), p.deferred)
	if err != nil {
		return nil, err
	}
	if p.Target != nil {
		if !sameTarget(p.Target, current.Target) || current.seen[situationKey(items[0].Situation)] {
			return nil, rejectedDraft(errors.New("review demand changed during evaluation"))
		}
		return items, nil
	}
	selected := selectApprovalFocus(items, focus, current.stockSenses, slots)
	if len(selected) == len(items) {
		return items, nil
	}
	filtered := make([]wire.Practice, 0, len(selected))
	for _, i := range selected {
		filtered = append(filtered, items[i])
	}
	return filtered, rejectedDraft(database.ErrDuplicatePractice)
}

// Optional annotations can add Uses after release. Only the frozen focus
// senses may satisfy novelty or collide with another selected practice.
func selectApprovalFocus(items []wire.Practice, focus map[string][]string, stock map[string]bool, slots int) []int {
	views := slices.Clone(items)
	for i, p := range items {
		views[i].Lines = slices.Clone(p.Lines)
		for j, line := range p.Lines {
			views[i].Lines[j].Uses = nil
			for _, use := range line.Uses {
				if slices.Contains(focus[p.ID], use.Sense) {
					views[i].Lines[j].Uses = append(views[i].Lines[j].Uses, use)
				}
			}
		}
	}
	return (selectionRules{stock: stock}).choose(views, make([]string, len(views)), slots)
}
