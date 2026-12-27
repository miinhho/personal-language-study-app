package generator

import (
	"context"
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
)

func reviseGloss(meaning string) string {
	return strings.Replace(approveLesson, `"cards":[]`, `"cards":[{"line":0,"surface":"bank on","field":"meaning","replacement":"`+meaning+`","reason":"단어 오류"}]`, 1)
}

func TestCorrectedMeaningResumesWithIndependentReview(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	offline := errors.New("offline")
	calls := 0
	publisher := Publisher{Request: withCoherenceChecks(t, func(_ context.Context, prompt string) (string, error) {
		calls++
		switch calls {
		case 1, 5, 7:
			return writeLesson(t, prompt, calls), nil
		case 2:
			return reviseGloss("신뢰하다"), nil
		case 3, 4:
			if !strings.HasPrefix(prompt, "Review one") || !strings.Contains(prompt, "신뢰하다") || strings.Contains(prompt, "단어 오류") {
				t.Fatal("expected independent review of corrected meaning", prompt)
			}
			if calls == 3 {
				return "", offline
			}
			return approveLesson, nil
		case 6, 8:
			return approveLesson, nil
		}
		t.Fatalf("unexpected call %d", calls)
		return "", nil
	})}
	if err := publisher.Daily(ctx, db, lex, "en"); !errors.Is(err, offline) {
		t.Fatal(err)
	}
	if n, err := learner.Unread(ctx, db, "en"); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	payload, err := publication.PendingReview(ctx, db, "en")
	if err != nil {
		t.Fatal(err)
	}
	var j job
	if err := json.Unmarshal([]byte(payload), &j); err != nil {
		t.Fatal(err)
	}
	if j.Edits != 1 || j.Feedback != "" || len(j.Previous) != 1 || j.Previous[0].Before != "의지하다" || j.Draft.Lines[0].Uses[0].Meaning != "신뢰하다" {
		t.Fatal(payload)
	}
	if err := publisher.Daily(ctx, db, lex, "en"); err != nil {
		t.Fatal(err)
	}
	if n, err := learner.Unread(ctx, db, "en"); err != nil || n != 3 || calls != 8 {
		t.Fatal(n, calls, err)
	}
}

func TestLocalCorrectionsShareRevisionLimitWithEditor(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	writes, reviews := 0, 0
	publisher := Publisher{Request: withCoherenceChecks(t, func(_ context.Context, prompt string) (string, error) {
		if strings.HasPrefix(prompt, "Review one") {
			reviews++
			if reviews <= 3 {
				return reviseGloss([]string{"신뢰하다", "믿다", "기대다"}[reviews-1]), nil
			}
			return approveLesson, nil
		}
		if strings.Contains(prompt, `"prior"`) {
			t.Fatal("unexpected editor call", prompt)
		}
		writes++
		return writeLesson(t, prompt, writes), nil
	})}
	if err := publisher.Daily(ctx, db, lex, "en"); err != nil {
		t.Fatal(err)
	}
	if n, err := learner.Unread(ctx, db, "en"); err != nil || n != 3 || writes != 4 || reviews != 6 {
		t.Fatal(n, writes, reviews, err)
	}
}

func TestConflictingGlossGetsFullEditorAfterLocalCorrection(t *testing.T) {
	ctx := t.Context()
	db, lex := dailyTestDB(t)
	stop := errors.New("stop before editor")
	calls := 0
	publisher := Publisher{Request: func(_ context.Context, prompt string) (string, error) {
		calls++
		switch calls {
		case 1:
			return writeLesson(t, prompt, calls), nil
		case 2:
			return reviseGloss("신뢰하다"), nil
		case 3:
			if !strings.HasPrefix(prompt, "Review one") {
				t.Fatal(prompt)
			}
			return reviseGloss("의지하다"), nil
		case 4:
			if !strings.Contains(prompt, "Resolve the ambiguity") || !strings.Contains(prompt, `"prior"`) || !strings.Contains(prompt, `"meaning":"신뢰하다"`) {
				t.Fatal("expected editor to clarify the corrected draft", prompt)
			}
			return "", stop
		}
		t.Fatal("unexpected call")
		return "", nil
	}}
	if err := publisher.Daily(ctx, db, lex, "en"); !errors.Is(err, stop) {
		t.Fatal(err)
	}
}
