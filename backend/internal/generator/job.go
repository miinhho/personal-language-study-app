package generator

import (
	"encoding/json/jsontext"
	"encoding/json/v2"

	"github.com/miinhho/personal-language-study-app/backend/internal/generator/plan"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
)

// Read older daily plans and checkpoints without forwarding their word lists.
type retiredVocabulary struct {
	Profile jsontext.Value `json:"learner"`
	Related jsontext.Value `json:"relatedSenses"`
	Stock   jsontext.Value `json:"stockLemmas"`
}

// The plan stores only the brief and replacement instructions. Assign a
// new manuscript ID and refresh learner history when it reaches the front.
type assignment struct {
	plan.Assignment
	RetryReason string `json:"retryReason,omitempty"`
	Exhausted   bool   `json:"exhausted,omitempty"`
}

// The final draft and its approval travel together across publication retries.
type job struct {
	Day         string `json:"day"`
	Slot        int    `json:"slot"`
	ID          string
	CreatedAt   int64
	Assignment  plan.Assignment
	Draft       *lesson.Draft
	Feedback    string
	FailedEdit  string `json:"failedEdit,omitempty"`
	Approved    bool
	Calls       int
	Replacement bool
}

func (j job) encode() (string, error) {
	data, err := json.Marshal(j)
	return string(data), err
}

func (j job) deferredAssignment() (string, error) {
	next := assignment{Assignment: j.Assignment, Exhausted: j.Replacement}
	if !next.Exhausted {
		next.RetryReason = "Choose a different premise and conversational goal in the assigned category."
		if j.Draft != nil {
			next.RetryReason += " Discarded premise: " + j.Draft.Situation
		}
		if j.Feedback != "" {
			next.RetryReason += " Issue: " + j.Feedback
		}
	}
	data, err := json.Marshal(next)
	return string(data), err
}
