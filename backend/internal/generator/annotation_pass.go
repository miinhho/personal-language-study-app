package generator

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// Keep each dialogue an independent failure domain. Accept a well-formed
// array too, but never salvage fragments of a broken JSON document.
func annotationRows(raw string, dst *[]annotationRow) {
	data := bytes.TrimSpace([]byte(raw))
	if len(data) == 0 {
		return
	}
	if data[0] == '[' {
		var rows []annotationRow
		if json.Unmarshal(data, &rows) == nil {
			*dst = rows
		}
		return
	}
	for line := range bytes.Lines(data) {
		var row annotationRow
		if json.Unmarshal(line, &row) != nil {
			continue
		}
		if row.Index != nil {
			*dst = append(*dst, row)
			continue
		}
		// A keyed response mirrors the request. Accept only an unambiguous
		// numeric mapping; never assign an index by the response position.
		var keyed map[int]annotationRow
		if json.Unmarshal(line, &keyed) != nil {
			continue
		}
		for index, entry := range keyed {
			if entry.Index == nil || *entry.Index == index {
				entry.Index = new(index)
				*dst = append(*dst, entry)
			}
		}
	}
}

type annotationRow struct {
	Index        *int             `json:"index"`
	Translations map[int]*string  `json:"translations,omitzero"`
	Chunks       jsontext.Value   `json:"chunks,omitzero"`
	Add          jsontext.Value   `json:"add,omitzero"`
	Repairs      []annotationVote `json:"repairs,omitzero"`
	Keep         jsontext.Value   `json:"keep,omitzero"`
}

// A reviewer may supply a new phrase translation inside keep. It is
// a proposal only: bind it to the exact card and send it to independent
// review. Dictionary links and final votes can never change a gloss.
func (r *annotationRow) separateRevisions(options []spanCandidate) {
	var votes []*annotationVote
	if r.Keep.Kind() != '[' || json.Unmarshal(r.Keep, &votes) != nil {
		return
	}
	kept := votes[:0]
	for _, v := range votes {
		if v != nil && v.Option != nil && *v.Option >= 0 && *v.Option < len(options) && v.Line != nil {
			c := options[*v.Option]
			if c.Line == *v.Line && c.Usage.Surface == v.Surface && strings.HasPrefix(c.Usage.Sense, "chunk:") && !sameCardMeaning(c.Usage.Meaning, v.Meaning) {
				r.Repairs = append(r.Repairs, *v)
				continue
			}
		}
		kept = append(kept, v)
	}
	if len(kept) != len(votes) {
		r.Keep, _ = json.Marshal(kept)
	}
}

func (r annotationRow) valid(p wire.Practice, stage string, options []spanCandidate) bool {
	if stage != "coverage" {
		var votes []*annotationVote
		if r.Keep.Kind() != '[' || json.Unmarshal(r.Keep, &votes) != nil {
			return false
		}
		for _, fix := range r.Repairs {
			if fix.Option == nil || *fix.Option < 0 || *fix.Option >= len(options) || fix.Line == nil || !releaseKorean(fix.Meaning) {
				return false
			}
			c := options[*fix.Option]
			if stage != "annotations" || !strings.HasPrefix(c.Usage.Sense, "chunk:") || c.Line != *fix.Line || c.Usage.Surface != fix.Surface || utf8.RuneCountInString(fix.Meaning) > 80 {
				return false
			}
		}
		for _, vote := range votes {
			if vote == nil {
				return false
			}
			idx := vote.resolve(options)
			if idx < 0 || (stage == "annotation_review" || !strings.HasPrefix(options[idx].Usage.Sense, "chunk:")) && !releaseKorean(vote.Test) {
				return false
			}
		}
		return true
	}
	var count int
	for j, line := range p.Lines {
		if line.Mine {
			count += len(boundaryOptions(line, j, p.Lang, count))
		}
	}
	if len(r.Translations) != count {
		return false
	}
	for i := range count {
		value, ok := r.Translations[i]
		if !ok || value != nil && !releaseKorean(*value) {
			return false
		}
	}
	if count == 0 && len(r.Chunks) == 0 && len(r.Add) == 0 {
		return false
	}
	return r.filterExtras(p, options, false) == 0
}

type extraQuote struct {
	Line       *int   `json:"line"`
	Surface    string `json:"surface"`
	Meaning    string `json:"meaning"`
	Definition string `json:"definition,omitempty"`
}

// Boundary translations are mandatory and checked separately. Validate
// optional proposals against the same literal text and dictionary options
// used to create cards. Never checkpoint an unresolvable proposal.
func (r *annotationRow) filterExtras(p wire.Practice, options []spanCandidate, drop bool) int {
	invalid := 0
	for _, raw := range []*jsontext.Value{&r.Chunks, &r.Add} {
		if len(*raw) == 0 {
			continue
		}
		var picks []extraQuote
		if raw.Kind() != '[' || json.Unmarshal(*raw, &picks) != nil {
			return -1
		}
		valid := slices.DeleteFunc(picks, func(q extraQuote) bool {
			if q.Line == nil || *q.Line < 0 || *q.Line >= len(p.Lines) || q.Surface == "" || !releaseKorean(q.Meaning) || utf8.RuneCountInString(q.Meaning) > 80 {
				return true
			}
			if raw == &r.Add {
				_, ok := resolveDefinition(options, *q.Line, q.Surface, q.Definition)
				return !ok
			}
			_, _, err := uniqueSurfaceRange(p.Lines[*q.Line].Text, q.Surface)
			return err != nil
		})
		if removed := len(picks) - len(valid); removed > 0 {
			invalid += removed
			if drop {
				*raw, _ = json.Marshal(valid)
			}
		}
	}
	return invalid
}

// The transcript and options define the identity of a pass. Save each valid
// dialogue against that identity before requesting only the missing rows.
// A retry uses local ordinals; checkpoints always use the original ordinals.
func (r reviewSession) collectAnnotations(ctx context.Context, items []wire.Practice, candidates suggestions, proof bool) (string, error) {
	stage := "coverage"
	if proof {
		stage = "annotations"
	}
	return r.annotationPass(ctx, items, candidates, stage)
}

func (r reviewSession) annotationPass(ctx context.Context, items []wire.Practice, candidates suggestions, stage string) (string, error) {
	proof := stage != "coverage"
	prompt := func(rows []wire.Practice) string {
		data := candidates.prompt(rows, stage)
		if data != "" && stage == "annotations" {
			return "When an exact reusable contextual phrase has an inaccurate, unnatural or underspecified Korean gloss, omit it from keep and give a corrected translation in a separate repairs array on that same dialogue. For each repair copy the original option number, line, surface and provide a new meaning. Preserve speaker, time, question polarity, negation, and scope. Reject fragments and wrong dictionary senses outright; never repair them. Never omit a useful clause merely because a longer one includes it. Use [] when no repair is needed. " + data
		}
		return data
	}
	full := prompt(items)
	if full == "" {
		return "", nil
	}
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(full)))
	persist := r.source.Planned && r.owner != "" && r.payload != ""
	accepted := make(map[int]annotationRow)
	if persist {
		raw, err := database.ReviewCheckpoint(ctx, r.db, r.lang, r.owner, r.payload, stage, digest)
		if err != nil {
			return "", err
		}
		if raw != "" {
			if err := json.Unmarshal([]byte(raw), &accepted); err != nil {
				return "", err
			}
		}
	}
	for attempt := 0; ; attempt++ {
		var subset []wire.Practice
		var indexes []int
		var rows []annotationRow
		for i, p := range items {
			if proof && len(candidates[p.ID]) == 0 {
				continue
			}
			if row, ok := accepted[i]; ok && row.Index != nil && *row.Index == i && row.valid(items[i], stage, candidates[items[i].ID]) {
				rows = append(rows, row)
			} else {
				indexes = append(indexes, i)
				subset = append(subset, p)
			}
		}
		if len(subset) == 0 {
			data, err := json.Marshal(rows)
			return string(data), err
		}
		if attempt >= 2 {
			return "", fmt.Errorf("%s: incomplete responses for %d dialogues", stage, len(subset))
		}
		if check := r.source.BeforeGroup; check != nil {
			if err := check(1); err != nil {
				return "", err
			}
		}
		raw, err := r.source.Annotate(ctx, prompt(subset))
		if err != nil {
			return "", fmt.Errorf("%s: %w", stage, err)
		}
		if r.source.Planned {
			if err := database.RecordStage(ctx, r.db, r.lang, r.id, stage, raw); err != nil {
				return "", err
			}
		}
		var replies []annotationRow
		annotationRows(raw, &replies)
		seen := make(map[int]bool)
		for _, row := range replies {
			if row.Index == nil || *row.Index < 0 || *row.Index >= len(indexes) {
				continue
			}
			i := indexes[*row.Index]
			if seen[i] {
				delete(accepted, i)
				continue
			}
			seen[i] = true
			if stage == "annotations" {
				row.separateRevisions(candidates[items[i].ID])
			}
			if stage == "coverage" && attempt > 0 {
				if n := row.filterExtras(items[i], candidates[items[i].ID], true); n > 0 {
					slog.Warn("rejected unresolved optional suggestions after retry", "count", n, "dialogue", i)
				}
			}
			if row.valid(items[i], stage, candidates[items[i].ID]) {
				row.Index = new(i)
				accepted[i] = row
			}
		}
		if persist {
			data, err := json.Marshal(accepted)
			if err != nil {
				return "", err
			}
			if err := database.SaveReviewCheckpoint(ctx, r.db, r.lang, r.owner, r.payload, stage, digest, string(data)); err != nil {
				return "", err
			}
		}
	}
}

func bilingualContext(items []wire.Practice) string {
	lines := make([][]string, len(items))
	for i, p := range items {
		for _, l := range p.Lines {
			lines[i] = append(lines[i], l.Translation)
		}
	}
	data, _ := json.Marshal(lines)
	return string(data)
}
