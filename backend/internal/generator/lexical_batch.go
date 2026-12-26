package generator

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"fmt"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// Keep only independently validated verdicts. A malformed row never supplies
// a patch. Ambiguous duplicate indices invalidate that slot, not its siblings.
func readLexicalRows(raw string, drafts []wire.Practice) ([]lexicalReport, error) {
	var entries []jsontext.Value
	if err := jsonv2.Unmarshal([]byte(raw), &entries); err != nil {
		return nil, err
	}
	if entries == nil || len(entries) > len(drafts) {
		return nil, fmt.Errorf("unexpected lexical batch size")
	}
	rows := make([]lexicalReport, len(drafts))
	seen := make([]bool, len(drafts))
	for _, entry := range entries {
		var key struct {
			Index *int `json:"index"`
		}
		if jsonv2.Unmarshal(entry, &key) != nil || key.Index == nil || *key.Index < 0 || *key.Index >= len(drafts) {
			continue
		}
		i := *key.Index
		var row lexicalReport
		if seen[i] {
			rows[i] = lexicalReport{}
			continue
		}
		seen[i] = true
		if jsonv2.Unmarshal(entry, &row, jsonv2.RejectUnknownMembers(true)) != nil {
			continue
		}
		row.Index = new(int)
		if _, err := validateReports([]lexicalReport{row}, 1, nil, drafts[i:i+1]); err == nil {
			row.Index = &i
			rows[i] = row
		}
	}
	return rows, nil
}

// The lexical checkpoint is a sparse array bound to the full original
// prompt. A missing row requires a new decision, even after a restart.
func (r reviewSession) lexicalBatch(ctx context.Context, lex *sql.DB, prompt string, drafts []wire.Practice, refs []sourceReading) (string, error) {
	persist := r.source.Planned && r.owner != "" && r.payload != ""
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(prompt)))
	var rows []lexicalReport
	if persist {
		raw, err := database.ReviewCheckpoint(ctx, r.db, r.lang, r.owner, r.payload, "lexical", digest)
		if err != nil {
			return "", err
		}
		if raw != "" {
			rows, _ = readLexicalRows(raw, drafts)
		}
	}
	save := func() (string, error) {
		data, err := json.Marshal(rows)
		if err == nil && persist {
			err = database.SaveReviewCheckpoint(ctx, r.db, r.lang, r.owner, r.payload, "lexical", digest, string(data))
		}
		return string(data), err
	}
	if rows == nil {
		raw, err := r.ask(ctx, "lexical", prompt)
		if err != nil {
			return "", err
		}
		rows, err = readLexicalRows(raw, drafts)
		if err != nil {
			return "", err
		}
		if _, err = save(); err != nil {
			return "", err
		}
	}
	var slots []int
	var subset []wire.Practice
	var alternatives []sourceReading
	for i, row := range rows {
		if row.Index == nil {
			slots = append(slots, i)
			subset = append(subset, drafts[i])
			alternatives = append(alternatives, refs[i])
		}
	}
	if len(slots) == 0 {
		data, err := json.Marshal(rows)
		return string(data), err
	}
	if check := r.source.BeforeGroup; check != nil {
		if err := check(1); err != nil {
			return "", err
		}
	}
	retry, err := r.lexicalPrompt(ctx, lex, subset, alternatives)
	if err != nil {
		return "", err
	}
	raw, err := r.ask(ctx, "lexical", "Repeat only these verdicts with fresh local indices. Check exact quote against translation, one turn per line and senses length against senseCount before returning.\n"+retry)
	if err != nil {
		return "", err
	}
	repaired, err := readLexicalRows(raw, subset)
	if err != nil {
		return "", err
	}
	var incomplete error
	for j, i := range slots {
		if repaired[j].Index == nil {
			incomplete = fmt.Errorf("missing valid lexical decision for draft %d after retry", i)
			continue
		}
		rows[i] = repaired[j]
		rows[i].Index = &i
	}
	result, err := save()
	if err != nil {
		return "", err
	}
	return result, incomplete
}
