package generator

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// Save the independently rechecked corrections before listening and release.
// Those later stages may span budget windows. Recreating a correction can
// change its wording and invalidate their checkpoints on every restart.
func (r reviewSession) applyCorrections(ctx context.Context, lex *sql.DB, candidates []wire.Practice, decisions []string) error {
	if !r.source.Planned || r.owner == "" || r.payload == "" || r.hasEnough(candidates, decisions) {
		return r.applyCorrectionsUncached(ctx, lex, candidates, decisions)
	}
	needed := false
	for _, reason := range decisions {
		needed = needed || strings.HasPrefix(reason, "교정:")
	}
	if !needed {
		return r.applyCorrectionsUncached(ctx, lex, candidates, decisions)
	}

	// IDs and timestamps are assigned again when the staged draft is parsed.
	// The actual text, annotations, decisions and proposed patches bind reuse.
	input := make([]wire.Practice, len(candidates))
	patches := make([]string, len(candidates))
	for i, p := range candidates {
		input[i] = p
		input[i].ID, input[i].CreatedAt = "", 0
		patches[i] = r.patches[p.ID]
	}
	data, err := json.Marshal(struct {
		Items              []wire.Practice
		Decisions, Patches []string
	}{input, decisions, patches})
	if err != nil {
		return err
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(append([]byte("corrections-v1:"), data...)))
	// The approved slot is replaced by the final selection checkpoint. Its
	// distinct digest prevents either kind of checkpoint being read as the other.
	raw, err := database.ReviewCheckpoint(ctx, r.db, r.lang, r.owner, r.payload, "approved", digest)
	if err != nil {
		return err
	}
	if raw != "" {
		var saved struct {
			Lines     [][]wire.Line `json:"lines"`
			Decisions []string      `json:"decisions"`
		}
		if err := json.Unmarshal([]byte(raw), &saved); err != nil {
			return err
		}
		if len(saved.Lines) != len(candidates) || len(saved.Decisions) != len(decisions) {
			return fmt.Errorf("invalid correction checkpoint")
		}
		for i := range candidates {
			candidates[i].Lines = saved.Lines[i]
			decisions[i] = saved.Decisions[i]
		}
		return nil
	}
	if err := r.applyCorrectionsUncached(ctx, lex, candidates, decisions); err != nil {
		return err
	}
	lines := make([][]wire.Line, len(candidates))
	for i, p := range candidates {
		lines[i] = p.Lines
	}
	rawBytes, err := json.Marshal(struct {
		Lines     [][]wire.Line `json:"lines"`
		Decisions []string      `json:"decisions"`
	}{lines, decisions})
	if err != nil {
		return err
	}
	return database.SaveReviewCheckpoint(ctx, r.db, r.lang, r.owner, r.payload, "approved", digest, string(rawBytes))
}
