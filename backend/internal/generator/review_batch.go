package generator

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"fmt"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// Validate independently so one bad response cannot discard good siblings.
// The model addresses the subset, but saved positions refer to the full batch.
func mergeReviewRows[T any](raw string, slots []int, drafts []wire.Practice, rows []*T, align func(*T, wire.Practice, int) bool) error {
	var entries []jsontext.Value
	if err := jsonv2.Unmarshal([]byte(raw), &entries); err != nil {
		return err
	}
	if entries == nil || len(entries) > len(slots) {
		return fmt.Errorf("unexpected review batch size")
	}
	seen := make([]bool, len(slots))
	for _, entry := range entries {
		var key struct {
			Index *int `json:"index"`
		}
		if jsonv2.Unmarshal(entry, &key) != nil || key.Index == nil || *key.Index < 0 || *key.Index >= len(slots) {
			continue
		}
		local := *key.Index
		i := slots[local]
		if seen[local] {
			rows[i] = nil
			continue
		}
		seen[local] = true
		var row T
		if jsonv2.Unmarshal(entry, &row, jsonv2.RejectUnknownMembers(true)) == nil && align(&row, drafts[i], i) {
			rows[i] = &row
		}
	}
	return nil
}

// A review checkpoint contains only validated rows, with null for missing
// slots. A smaller retry uses local indexes in its request and response.
// Translate them back to the original positions before saving any result.
func reviewBatch[T any](ctx context.Context, r reviewSession, stage, prompt string, drafts []wire.Practice, align func(*T, wire.Practice, int) bool, retryPrompt func([]wire.Practice, []int) (string, error)) ([]*T, error) {
	rows := make([]*T, len(drafts))
	persist := r.source.Planned && r.owner != "" && r.payload != ""
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(prompt)))
	resumed := false
	if persist {
		raw, err := database.ReviewCheckpoint(ctx, r.db, r.lang, r.owner, r.payload, stage, digest)
		if err != nil {
			return nil, err
		}
		if raw != "" {
			all := make([]int, len(rows))
			for i := range rows {
				all[i] = i
			}
			resumed = mergeReviewRows(raw, all, drafts, rows, align) == nil
		}
	}
	for attempt := 0; ; attempt++ {
		var slots []int
		var subset []wire.Practice
		for i, row := range rows {
			if row == nil {
				slots = append(slots, i)
				subset = append(subset, drafts[i])
			}
		}
		if len(slots) == 0 {
			if stage == "listener" && attempt == 0 && r.source.BeforeGroup != nil {
				if err := r.source.BeforeGroup(1); err != nil {
					return nil, err
				}
			}
			return rows, nil
		}
		retry := resumed || attempt > 0
		if attempt >= 2 || resumed && attempt > 0 {
			return nil, fmt.Errorf("missing valid %s rows for drafts %v after retry", stage, slots)
		}
		if check := r.source.BeforeGroup; check != nil && (retry || stage == "listener") {
			calls := 1
			if stage == "listener" {
				calls++ // reserve the release check as well
			}
			if err := check(calls); err != nil {
				return nil, err
			}
		}
		if retry {
			var err error
			prompt, err = retryPrompt(subset, slots)
			if err != nil {
				return nil, err
			}
		}
		raw, err := r.ask(ctx, stage, prompt)
		if err != nil {
			return nil, err
		}
		if err := mergeReviewRows(raw, slots, drafts, rows, align); err != nil {
			return nil, fmt.Errorf("%s: %w", stage, err)
		}
		if persist {
			data, err := json.Marshal(rows)
			if err != nil {
				return nil, err
			}
			if err = database.SaveReviewCheckpoint(ctx, r.db, r.lang, r.owner, r.payload, stage, digest, string(data)); err != nil {
				return nil, err
			}
		}
	}
}
