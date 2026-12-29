package review

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"strings"

	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
)

// Resolve handles daily manuscripts. Import and enrichment use Parse and
// cannot submit changes to a live generation checkpoint.
func Resolve(ctx context.Context, db *sql.DB, lang string, original lesson.Draft, raw string) (Verdict, error) {
	var report struct {
		Decision string   `json:"decision"`
		Reason   string   `json:"reason"`
		Changes  *changes `json:"changes"`
	}
	if err := json.Unmarshal([]byte(raw), &report, json.RejectUnknownMembers(true)); err != nil {
		return Verdict{}, lesson.Invalid("review", "return only a verdict and sparse changes, never draft, uses, chunks, sense or lemma: %v", err)
	}
	v := Verdict{Decision: report.Decision, Reason: report.Reason}
	if !v.consistent(report.Changes != nil) {
		return Verdict{}, lesson.Invalid("review", "incorrect decision, reason or changes")
	}
	if report.Changes != nil {
		draft, err := report.Changes.apply(ctx, db, lang, original)
		if err != nil {
			return Verdict{}, err
		}
		v.Draft = draft
	}
	return v, nil
}

const (
	Approve = "approve"
	Correct = "correct"
	Reject  = "reject"
)

type Verdict struct {
	Decision string        `json:"decision"`
	Reason   string        `json:"reason,omitempty"`
	Draft    *lesson.Draft `json:"draft,omitempty"`
}

// The publisher verifies the candidate against the dictionary and assigned slot.
func Parse(raw string) (Verdict, error) {
	var v Verdict
	if err := json.Unmarshal([]byte(raw), &v, json.RejectUnknownMembers(true)); err != nil {
		return Verdict{}, err
	}
	if v.consistent(v.Draft != nil) {
		return v, nil
	}
	return Verdict{}, errors.New("inconsistent editorial decision, reason or draft")
}

func (v Verdict) consistent(edited bool) bool {
	switch v.Decision {
	case Approve:
		return !edited && v.Reason == ""
	case Correct:
		return edited && strings.TrimSpace(v.Reason) != ""
	case Reject:
		return !edited && strings.TrimSpace(v.Reason) != ""
	}
	return false
}
