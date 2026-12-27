package generator

import (
	"crypto/rand"
	"encoding/json/v2"
	"strings"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/generator/author"
	"github.com/miinhho/personal-language-study-app/backend/internal/generator/plan"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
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
	Revised       bool `json:"Revised,omitempty"` // previously stored single revision
	Edits         int  `json:"edits,omitempty"`
	Repaired      bool // repair of the data contract or dictionary references
	InvalidReview bool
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
	j.InvalidReview = false
	j.Draft = &draft
	j.Feedback = ""
	return true
}
