package generator

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func alignVerdict(row *lexicalReport, p wire.Practice, index int) bool {
	row.Index = new(int)
	if _, err := validateReports([]lexicalReport{*row}, 1, nil, []wire.Practice{p}); err != nil {
		return false
	}
	row.Index = &index
	return true
}

func (r reviewSession) lexicalBatch(ctx context.Context, lex *sql.DB, prompt string, drafts []wire.Practice, refs []sourceReading) (string, error) {
	retry := func(items []wire.Practice, slots []int) (string, error) {
		alternatives := make([]sourceReading, len(slots))
		for j, i := range slots {
			alternatives[j] = refs[i]
		}
		body, err := r.lexicalPrompt(ctx, lex, items, alternatives)
		return "Repeat only these verdicts with fresh local indices. Check exact quote against translation, one turn per line and senses length against senseCount before returning.\n" + body, err
	}
	rows, err := reviewBatch(ctx, r, "lexical", prompt, drafts, alignVerdict, retry)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(rows)
	return string(data), err
}
