package generator

import (
	"context"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/generator/review"
	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
)

func TestTranscriptGapReturnsOnlyThisDraftToEditing(t *testing.T) {
	db, lex := dailyTestDB(t)
	writes, edits, reviews, proofs := 0, 0, 0, 0
	source := Publisher{Request: func(ctx context.Context, prompt string) (string, error) {
		switch {
		case strings.HasPrefix(prompt, "You are a critical native dialogue editor"):
			proofs++
			if !strings.Contains(prompt, "bank on you") || strings.Contains(prompt, "Review data") || strings.Contains(prompt, "도움 요청") || strings.Contains(prompt, "믿고") {
				t.Fatal(prompt)
			}
			if proofs == 1 {
				n, err := learner.Unread(ctx, db, "en")
				if err != nil || n != 0 {
					t.Fatal(n, err)
				}
				return `{"question":"요청","answer":"무관한 답","gap":"대답이 질문과 연결되지 않습니다."}`, nil
			}
			return `{"question":"요청","answer":"수락","gap":""}`, nil
		case strings.HasPrefix(prompt, "Produce one corrected"):
			edits++
			if !strings.Contains(prompt, "대답이 질문과 연결되지 않습니다.") {
				t.Fatal(prompt)
			}
			return writeLesson(t, prompt, 100), nil
		case strings.HasPrefix(prompt, "Produce one short"):
			writes++
			return writeLesson(t, prompt, writes), nil
		default:
			reviews++
			if strings.Contains(prompt, "대답이 질문과 연결되지 않습니다.") {
				t.Fatal("leaked earlier verdict")
			}
			return approveLesson, nil
		}
	}}
	if err := source.Daily(t.Context(), db, lex, "en"); err != nil || writes != 3 || edits != 1 || reviews != 4 || proofs != 4 {
		t.Fatal(writes, edits, reviews, proofs, err)
	}
	var n int
	if err := db.QueryRow("select count(*) from generation_history where stage='coherence' and json_extract(payload,'$.decision')='revise'").Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}
func TestIncompleteCoherenceResponseIsNotApproval(t *testing.T) {
	for _, raw := range []string{`{}`, `{"question":"q","answer":"a"}`, `{"question":"","answer":"a","gap":""}`, `{"question":"q","answer":"a","gap":" "}`} {
		if _, err := review.CheckTranscript(raw); err == nil {
			t.Fatal(raw)
		}
	}
}
