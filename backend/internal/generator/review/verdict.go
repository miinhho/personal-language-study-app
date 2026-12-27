package review

import (
	"encoding/json/v2"
	"errors"
	"strings"

	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
)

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
	switch v.Decision {
	case Approve:
		if v.Draft == nil && v.Reason == "" {
			return v, nil
		}
	case Correct:
		if strings.TrimSpace(v.Reason) != "" && v.Draft != nil {
			return v, nil
		}
	case Reject:
		if strings.TrimSpace(v.Reason) != "" && v.Draft == nil {
			return v, nil
		}
	}
	return Verdict{}, errors.New("inconsistent editorial decision, reason or draft")
}
