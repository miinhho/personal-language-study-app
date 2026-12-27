package generator

import (
	"crypto/rand"
	"encoding/json/v2"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/generator/plan"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
)

// The final draft and its approval travel together across publication retries.
type job struct {
	Day        string `json:"day"`
	Slot       int    `json:"slot"`
	ID         string
	CreatedAt  int64
	Assignment plan.Assignment
	Draft      *lesson.Draft
	Feedback   string
	Approved   bool
}

func (j job) encode() (string, error) {
	data, err := json.Marshal(j)
	return string(data), err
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
