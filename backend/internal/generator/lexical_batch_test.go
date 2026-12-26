package generator

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestContiguousEvidenceDoesNotCrossOrSkipTurns(t *testing.T) {
	lines := []wire.Line{{Translation: "시작할까?"}, {Translation: "응. 같이 가자."}, {Translation: "좋아."}}
	turns := []turnComparisonEvidence{}
	for _, q := range []string{"시작할까?", "응.", "같이 가자.", "좋아."} {
		turns = append(turns, turnComparisonEvidence{Quote: q, Inference: "한국어 의미", Match: true})
	}
	if !alignedQuotes(turns, lines) {
		t.Fatal("unique contiguous clauses should align to their own turn")
	}
	lines[1].Translation = "응. 내일 같이 가자."
	if alignedQuotes(turns, lines) {
		t.Fatal("ignored an intervening word")
	}
	lines[1].Translation = "응. 같이 가자."
	lines[2].Translation = "응. 좋아."
	if alignedQuotes(turns, lines) {
		t.Fatal("ambiguous split quote")
	}
	for i, n := range []int{0, 1, 1, 2} {
		turns[i].Line = &n
	}
	if !alignedQuotes(turns, lines) {
		t.Fatal("line indices resolve the repeated phrase")
	}
	turns[1].Line = turns[3].Line
	if alignedQuotes(turns, lines) {
		t.Fatal("reordered evidence")
	}
	turns[1].Line = nil
	if alignedQuotes(turns, lines) {
		t.Fatal("mixed implicit and explicit lines")
	}
}

func TestLexicalRetryPersistsValidSiblingAcrossBudgetBoundary(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	db := studyDB(t, filepath.Join(t.TempDir(), "study.sqlite"))
	if ok, err := database.ReserveGeneration(ctx, db, "en", "owner", 2); err != nil || !ok {
		t.Fatal(err)
	}
	const payload = `{"group":1}`
	if err := database.StageReview(ctx, db, "en", "owner", payload); err != nil {
		t.Fatal(err)
	}
	p, err := ParseDraft(ctx, lex, draft, "en")
	if err != nil {
		t.Fatal(err)
	}
	q, err := ParseDraft(ctx, lex, draft, "en")
	if err != nil {
		t.Fatal(err)
	}
	q.ID = "second"
	q.Lines[0].Translation = "기차가 왔어요!"
	items := []wire.Practice{p, q}
	refs := []sourceReading{{Intent: "첫 번째 판단"}, {Intent: "두 번째 판단"}}
	calls := 0
	limit := errors.New("limit")
	source := StockSource{Planned: true, BeforeGroup: func(n int) error {
		if n != 1 {
			t.Fatal("wrong retry budget", n)
		}
		return limit
	}, Request: func(_ context.Context, prompt string) (string, error) {
		calls++
		switch calls {
		case 1:
			return strings.Replace(approvalForPrompt(t, prompt, ""), "기차가 왔어요!", "내가 탔어!", 1), nil
		case 2:
			if strings.Contains(prompt, "우리 기차야!") || strings.Contains(prompt, "첫 번째 판단") || !strings.Contains(prompt, "두 번째 판단") || !strings.Contains(prompt, "기차가 왔어요!") {
				t.Fatal("retry includes valid sibling or wrong reference")
			}
			return `[{"index":0,"decision":"교정: 의미 오류","edits":[{"line":0,"field":"translation","value":"우리 기차다!"}]}]`, nil
		default:
			t.Fatal("repeated a validated review")
			return "", nil
		}
	}}
	for attempt := range 3 {
		run := source.session(db, "en", "run")
		run.owner, run.payload, run.indexed = "owner", payload, true
		reasons, err := run.initialLexical(ctx, lex, items, refs...)
		if attempt == 0 {
			if !errors.Is(err, limit) || len(run.patches) != 0 {
				t.Fatal(err, run.patches)
			}
			source.BeforeGroup = nil
			continue
		}
		if err != nil || calls != 2 || reasons[0] != "" || reasons[1] != "교정: 의미 오류" || len(run.patches) != 1 || !strings.Contains(run.patches[q.ID], "우리 기차다!") {
			t.Fatal(err, calls, reasons, run.patches)
		}
	}
}

func TestInvalidLexicalRetryCannotApprove(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	p, err := ParseDraft(ctx, lex, draft, "en")
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	run := StockSource{Request: func(context.Context, string) (string, error) { calls++; return `[{"index":0,"decision":"ok"}]`, nil }}.session(nil, "en", "run")
	if result, err := run.initialLexical(ctx, lex, []wire.Practice{p}, sourceReading{}); err == nil || result != nil || calls != 2 {
		t.Fatal(err, calls, result)
	}
}
