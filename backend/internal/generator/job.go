package generator

import (
	"crypto/rand"
	"encoding/json/v2"
	"fmt"
	"strings"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/generator/author"
	"github.com/miinhho/personal-language-study-app/backend/internal/generator/plan"
	"github.com/miinhho/personal-language-study-app/backend/internal/generator/review"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

type reviewStage string

const (
	editorial  reviewStage = ""
	transcript reviewStage = "transcript"
	approved   reviewStage = "approved"
)

// A job contains the entire draft or the feedback needed to repair it.
// Persist the next action before spending another model call.
type job struct {
	Day           string `json:"day"`
	Slot          int    `json:"slot"`
	ID            string
	CreatedAt     int64
	Assignment    plan.Assignment
	Draft         *lesson.Draft
	Feedback      string
	Edits         int         `json:"edits,omitempty"`
	Repaired      bool        // repair of the data contract or dictionary references
	Stage         reviewStage `json:"stage,omitempty"`
	InvalidReview bool
	Previous      []review.CardChange `json:"previous,omitempty"`
}

func (j job) encode() (string, error) {
	data, err := json.Marshal(j)
	return string(data), err
}

// An edit is bound to its existing draft. Only a writer receives user history.
func (j job) prompt(lang string) (string, error) {
	if j.Draft == nil {
		return author.Write(lang, j.Assignment, j.Feedback)
	}
	return author.Edit(lang, j.Assignment.Category, *j.Draft, j.Feedback)
}

func (j job) replacement(now time.Time) (string, error) {
	// If this attempt fails, atomically stage a fresh job with only the
	// failed premise and the reason. Never pass the discarded draft as an edit.
	next := job{ID: rand.Text(), CreatedAt: now.UnixMilli(), Day: j.Day, Slot: j.Slot, Assignment: j.Assignment}
	next.Feedback = "Choose a different premise and conversational goal in the assigned category."
	if j.Draft != nil {
		next.Feedback += " Discarded premise: " + j.Draft.Situation
	}
	if j.Feedback != "" {
		next.Feedback += " Issue: " + j.Feedback
	}
	return next.encode()
}

// acceptDraft leaves the original corrections in place when a malformed
// edit must be requested again, including across restarts.
func (j *job) acceptDraft(raw string) bool {
	var draft lesson.Draft
	if err := json.Unmarshal([]byte(raw), &draft, json.RejectUnknownMembers(true)); err != nil {
		if j.Repaired {
			return false
		}
		j.Repaired = true
		j.Feedback = strings.TrimSpace(j.Feedback + "\nReturn one complete JSON dialogue matching the contract. " + err.Error())
		return true
	}
	// Malformed reports are counted per reviewed draft, never across edits.
	j.Stage = editorial
	j.InvalidReview = false
	j.Draft = &draft
	j.Feedback = ""
	return true
}

// Keep only the last requested semantic changes. A reversal needs a clearer
// context from the editor, never a blind swap or a hint to the next reviewer.
func (j *job) recordReview(p wire.Practice, verdict review.Verdict) bool {
	previous := j.Previous
	j.Previous = verdict.Changes(p)
	j.Feedback = verdict.Feedback
	conflict := false
	for _, next := range j.Previous {
		for _, old := range previous {
			if old.ReversedBy(next) {
				j.Feedback += fmt.Sprintf("\nLine %d at UTF-16 start %d: the proposed %s for %q reverses the previous correction (%q to %q). Resolve the ambiguity instead of reverting. Clarify the wording in context and align translation and cards. If no sense fits cleanly, choose a different clearly attested use and retain the useful expression as a complete phrase.", next.Line, next.Start, next.Field, next.Surface, old.Before, old.After)
				conflict = true
			}
		}
	}
	return conflict
}
