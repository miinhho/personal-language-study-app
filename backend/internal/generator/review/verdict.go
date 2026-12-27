package review

import (
	"context"
	"database/sql"
	"encoding/json/jsontext"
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
	cardsOnly      bool
	setupOnly      bool
	Decision       Decision     `json:"decision"`
	Feedback       string       `json:"feedback"`
	DiscardedCards int          `json:"discardedCards,omitempty"`
	Review         reviewReport `json:"review"`
}

type reportFields struct {
	Listeners          [][]string `json:"listeners"`
	QuotedAudience     []string   `json:"quotedAudience"`
	CategoryConflict   *string    `json:"categoryConflict"`
	Participants       []string   `json:"participants"`
	Literal            string     `json:"literal"`
	Setup              *string    `json:"setup"`
	CorrectedSituation string     `json:"correctedSituation,omitempty"`
	Dialogue           *string    `json:"dialogue"`
	Replace            *bool      `json:"replace"`
}

// A malformed card must not invalidate independent findings about the scene.
type rawReport struct {
	reportFields
	Cards []jsontext.Value `json:"cards"`
}

type reviewReport struct {
	reportFields
	Cards []cardFinding `json:"cards"`
}

// InvalidReport identifies a model response that needs a fresh review.
// Storage errors and context cancellation must not consume that retry.
type InvalidReport struct{ error }

func (e *InvalidReport) Unwrap() error { return e.error }

func Parse(ctx context.Context, lex *sql.DB, p wire.Practice, raw string) (Verdict, error) {
	report, findings, err := parseReport(raw, p.Lines)
	if err != nil {
		return Verdict{}, &InvalidReport{err}
	}
	v := Verdict{Decision: Approve, Review: reviewReport{reportFields: report.reportFields}}
	var invalid *InvalidReport
	for _, rawCard := range report.Cards {
		card, err := checkCard(ctx, lex, p, rawCard)
		if err != nil {
			if !errors.As(err, &invalid) {
				return Verdict{}, err
			}
			v.DiscardedCards++
			continue
		}
		v.Review.Cards = append(v.Review.Cards, card)
	}
	// Retry an unusable report, but never let a second vote erase a valid
	// objection. Mixed reports always go through editing or replacement.
	if invalid != nil && len(findings) == 0 && len(v.Review.Cards) == 0 {
		return Verdict{}, invalid
	}
	v.setupOnly = invalid == nil && len(findings) == 1 && *report.Setup != "" && len(v.Review.Cards) == 0
	v.cardsOnly = !*report.Replace && invalid == nil && len(findings) == 0 && len(v.Review.Cards) > 0
	for _, card := range v.Review.Cards {
		findings = append(findings, card.feedback())
	}
	v.Feedback = strings.Join(findings, "\n")
	proposal := strings.TrimSpace(report.CorrectedSituation)
	if len(findings) == 0 && (*report.Replace || (proposal != "" && proposal != strings.TrimSpace(p.Situation))) {
		return Verdict{}, &InvalidReport{errors.New("replacement requires a reason")}
	}
	if len(findings) > 0 {
		v.Decision = Revise
		if (*report.Replace && *report.Dialogue != "") || *report.CategoryConflict != "" {
			v.Decision = Reject
		}
	}
	return v, nil
}

func parseReport(raw string, lines []wire.Line) (rawReport, []string, error) {
	var report rawReport
	if err := json.Unmarshal([]byte(raw), &report, json.RejectUnknownMembers(true)); err != nil {
		return report, nil, fmt.Errorf("invalid review: %w", err)
	}
	if strings.TrimSpace(report.Literal) == "" || report.Setup == nil || report.Dialogue == nil || report.Cards == nil || report.Replace == nil {
		return report, nil, errors.New("incomplete review")
	}
	if report.CategoryConflict == nil || report.QuotedAudience == nil || len(report.Participants) == 0 {
		return report, nil, errors.New("missing participant audit")
	}
	for i, person := range report.Participants {
		if slices.Contains(report.Participants[:i], person) {
			return report, nil, errors.New("duplicate participant")
		}
		if len(person) != 1 || person[0] < 'A' || person[0] > 'Z' {
			return report, nil, errors.New("invalid participant ID")
		}
	}
	if len(report.Listeners) != len(lines) {
		return report, nil, errors.New("incomplete listener audit")
	}
	var findings []string
	for i, listeners := range report.Listeners {
		if len(listeners) == 0 {
			return report, nil, errors.New("missing listener")
		}
		for _, listener := range listeners {
			if strings.TrimSpace(listener) == "" {
				return report, nil, errors.New("blank listener")
			}
			if !slices.Contains(report.Participants, listener) {
				return report, nil, errors.New("listener absent from participant audit")
			}
			if listener != listeners[0] {
				findings = append(findings, fmt.Sprintf("%d번째 발화 안에서 말을 건 대상이 달라집니다. 한 사람에게 이어서 말하도록 고치세요.", i+1))
				break
			}
		}
	}
	if !slices.Contains(report.Participants, "A") || !slices.Contains(report.Participants, "B") {
		return report, nil, errors.New("missing speaker ID")
	}
	if len(report.Participants) == 2 && len(findings) == 0 {
		for i, line := range lines {
			if report.Listeners[i][0] == speakerID(line) && *report.Dialogue == "" {
				return report, nil, errors.New("listener audit contradicts the speaker assignments without a dialogue finding")
			}
		}
	}
	if len(report.Participants) != 2 {
		findings = append(findings, "두 사람만 서로에게 말하도록 대사를 고치세요. 발화와 청자에서 식별한 역할: "+strings.Join(report.Participants, ", "))
	}
	for _, issue := range []string{*report.CategoryConflict, *report.Setup, *report.Dialogue} {
		if issue != "" {
			if strings.TrimSpace(issue) == "" {
				return report, nil, errors.New("blank review finding")
			}
			findings = append(findings, issue)
		}
	}
	return report, findings, nil
}
