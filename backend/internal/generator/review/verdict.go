package review

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

type Decision string

const (
	Approve Decision = "approve"
	Revise  Decision = "revise"
	Reject  Decision = "reject"
)

// The reviewer supplies separate findings. Only the PC decides whether
// every learner-facing view passed. Persist both findings and disposition.
type Verdict struct {
	Decision Decision     `json:"decision"`
	Feedback string       `json:"feedback"`
	Review   reviewReport `json:"review"`
}

type reviewReport struct {
	Listeners        [][]string `json:"listeners"`
	QuotedAudience   []string   `json:"quotedAudience"`
	CategoryConflict *string    `json:"categoryConflict"`
	Participants     []string   `json:"participants"`
	Literal          string     `json:"literal"`
	Setup            *string    `json:"setup"`
	Dialogue         *string    `json:"dialogue"`
	Cards            *string    `json:"cards"`
	Replace          *bool      `json:"replace"`
}

func Parse(raw string, lines []wire.Line) (Verdict, error) {
	var report reviewReport
	if err := json.Unmarshal([]byte(raw), &report, json.RejectUnknownMembers(true)); err != nil {
		return Verdict{}, fmt.Errorf("invalid review: %w", err)
	}
	if strings.TrimSpace(report.Literal) == "" || report.Setup == nil || report.Dialogue == nil || report.Cards == nil || report.Replace == nil {
		return Verdict{}, errors.New("incomplete review")
	}
	if report.CategoryConflict == nil || report.QuotedAudience == nil || len(report.Participants) == 0 {
		return Verdict{}, errors.New("missing participant audit")
	}
	for i, person := range report.Participants {
		if slices.Contains(report.Participants[:i], person) {
			return Verdict{}, errors.New("duplicate participant")
		}
		if strings.TrimSpace(person) == "" {
			return Verdict{}, errors.New("empty participant")
		}
	}
	if len(report.Listeners) != len(lines) {
		return Verdict{}, errors.New("incomplete listener audit")
	}
	var findings []string
	for i, listeners := range report.Listeners {
		if len(listeners) == 0 {
			return Verdict{}, errors.New("missing listener")
		}
		for _, listener := range listeners {
			if strings.TrimSpace(listener) == "" {
				return Verdict{}, errors.New("blank listener")
			}
			if !slices.Contains(report.Participants, listener) {
				return Verdict{}, errors.New("listener absent from participant audit")
			}
			if listener != listeners[0] {
				findings = append(findings, fmt.Sprintf("%d번째 발화 안에서 말을 건 대상이 달라집니다. 한 사람에게 이어서 말하도록 고치세요.", i+1))
				break
			}
		}
	}
	// A speaker may have several consecutive turns. With two live roles,
	// speaker identity must still correspond one-to-one with listener identity.
	if len(report.Participants) == 2 && len(lines) > 0 && len(findings) == 0 {
		for i := 1; i < len(lines); i++ {
			sameSpeaker := lines[i].Mine == lines[0].Mine
			sameListener := report.Listeners[i][0] == report.Listeners[0][0]
			if sameSpeaker != sameListener {
				if *report.Dialogue == "" {
					return Verdict{}, errors.New("listener audit contradicts the speaker assignments without a dialogue finding")
				}
				break
			}
		}
	}
	if len(report.Participants) != 2 {
		findings = append(findings, "두 사람만 서로에게 말하도록 대사를 고치세요. 발화와 청자에서 식별한 역할: "+strings.Join(report.Participants, ", "))
	}
	for _, issue := range []string{*report.CategoryConflict, *report.Setup, *report.Dialogue, *report.Cards} {
		if issue != "" {
			if strings.TrimSpace(issue) == "" {
				return Verdict{}, errors.New("blank review finding")
			}
			findings = append(findings, issue)
		}
	}
	v := Verdict{Decision: Approve, Review: report, Feedback: strings.Join(findings, "\n")}
	if *report.Replace && len(findings) == 0 {
		return Verdict{}, errors.New("replacement requires a reason")
	}
	if len(findings) > 0 {
		v.Decision = Revise
		if *report.Replace || *report.CategoryConflict != "" {
			v.Decision = Reject
		}
	}
	return v, nil
}
