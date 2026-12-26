// Package generator prepares grounded prompts and verifies model output locally.
package generator

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func contains(text string, scripts ...*unicode.RangeTable) bool {
	return strings.ContainsFunc(text, func(r rune) bool { return unicode.In(r, scripts...) })
}

func validCategory(category string) bool {
	if category != strings.TrimSpace(category) || !contains(category, unicode.Hangul) {
		return false
	}
	for _, r := range category {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(" ·&/-", r) {
			return false
		}
	}
	return true
}

func kanaReading(reading string) bool {
	kana := false
	for _, r := range reading {
		switch {
		case unicode.In(r, unicode.Hiragana, unicode.Katakana):
			kana = true
		case unicode.IsPunct(r), unicode.IsSpace(r), strings.ContainsRune("ーｰﾞﾟ\u3099\u309a〜～", r):
		default:
			return false
		}
	}
	return kana
}

// Parse accepts one practice. ACP supplies content only, while offline imports
// may already have a stable ID and creation time.
func Parse(ctx context.Context, lexicon *sql.DB, src io.Reader, requested string) (wire.Practice, error) {
	return parse(ctx, lexicon, src, requested, importedPractice)
}

type inputKind int

const (
	importedPractice inputKind = iota
	legacyDraft
	plannedDialogue
	localizationSource // internal preflight only, never eligible for review or storage
)

func parse(ctx context.Context, lexicon *sql.DB, src io.Reader, requested string, kind inputKind) (wire.Practice, error) {
	draftMode := kind != importedPractice
	sourceOnly := kind == localizationSource
	if sourceOnly {
		kind = plannedDialogue
	}
	var p wire.Practice
	const maxBytes = 500_000
	data, err := io.ReadAll(io.LimitReader(src, maxBytes+1))
	if err != nil {
		return p, err
	}
	if len(data) > maxBytes {
		return p, errors.New("practice exceeds 500 KB")
	}
	if err := json.Unmarshal(data, &p, json.RejectUnknownMembers(true)); err != nil {
		return p, err
	}
	// Only the independently reviewed enrichment step can supply chunks.
	if requested != "" {
		for _, line := range p.Lines {
			if len(line.Chunks) > 0 {
				return p, errors.New("unreviewed chunks in draft")
			}
		}
	}
	if requested != "" && requested != p.Lang {
		return p, errors.New("wrong requested language")
	}
	// A planned dialogue has a separate check of its spoken outcome. Once
	// the goal is achieved, additional turns can force pointless restatement.
	minLines := 4
	if kind == plannedDialogue {
		minLines = 2
	}
	if requested != "" && (len(p.Lines) < minLines || len(p.Lines) > 8) {
		return p, fmt.Errorf("generated practice requires %d-8 lines", minLines)
	}
	// A planned draft uses a private working description until ApplyEditorial
	// supplies and validates the actual learner-facing Korean situation.
	if requested != "" && kind != plannedDialogue && !contains(p.Situation, unicode.Hangul) {
		return p, errors.New("generated practice requires a Korean situation")
	}
	if requested != "" && !validCategory(p.Category) {
		return p, errors.New("generated practice requires a Korean category label")
	}
	if requested != "" || p.ID == "" {
		p.ID = rand.Text()
	}
	if requested != "" || p.CreatedAt == 0 {
		p.CreatedAt = time.Now().UnixMilli()
	}
	// False and zero are valid values, so distinguish missing fields from their
	// decoded defaults. Only ACP drafts may omit both offsets.
	var required struct {
		Lines []struct {
			Mine *bool          `json:"mine"`
			Uses jsontext.Value `json:"uses"`
		} `json:"lines"`
	}
	if err := json.Unmarshal(data, &required); err != nil {
		return p, err
	}
	var omitted error
	retained := 0
	for i, l := range p.Lines {
		if kind == plannedDialogue && p.Lang == "en" {
			// Kana readings are part of the Japanese projection only.
			p.Lines[i].Reading = ""
		}
		if required.Lines[i].Mine == nil {
			return p, fmt.Errorf("line %d: specify mine", i)
		}
		// The adapter sometimes omits the empty array on unannotated turns.
		// Preserve explicit null as invalid and keep imported contracts strict.
		rawUses := required.Lines[i].Uses
		if draftMode && rawUses == nil {
			p.Lines[i].Uses = []wire.Usage{}
		}
		if len(l.Uses) == 0 {
			continue
		}
		var positions []struct {
			Start jsontext.Value `json:"start"`
			End   jsontext.Value `json:"end"`
		}
		if err := json.Unmarshal(rawUses, &positions); err != nil {
			return p, err
		}
		resolved := l.Uses[:0]
		for j, u := range l.Uses {
			offsets := positions[j]
			switch {
			case offsets.Start == nil && offsets.End == nil && draftMode:
				u, err = inferUsage(ctx, lexicon, p.Lang, l.Text, u, kind)
				if err != nil {
					failure := fmt.Errorf("line %d use %d: %w", i, j, err)
					if kind != plannedDialogue || errors.Is(err, errLexicon) || ctx.Err() != nil {
						return p, failure
					}
					// The planner and review target still require their exact senses.
					// Discard only an inferred annotation, never the underlying speech.
					if omitted == nil {
						omitted = failure
					}
					continue
				}
			case offsets.Start == nil || offsets.End == nil:
				return p, fmt.Errorf("line %d: specify both offsets for %q", i, u.Surface)
			case bytes.Equal(bytes.TrimSpace(offsets.Start), []byte("null")) || bytes.Equal(bytes.TrimSpace(offsets.End), []byte("null")):
				return p, fmt.Errorf("line %d: offsets cannot be null", i)
			}
			resolved = append(resolved, u)
		}
		p.Lines[i].Uses = resolved
		retained += len(resolved)
	}
	if retained == 0 && omitted != nil {
		return p, omitted
	}
	if sourceOnly {
		// Check the wire invariants even for missing display text. Blank fields
		// receive an invalid marker only here, never in the corrected output.
		for i := range p.Lines {
			line := &p.Lines[i]
			if strings.TrimSpace(line.Translation) == "" {
				line.Translation = "-"
			}
			for j := range line.Uses {
				if strings.TrimSpace(line.Uses[j].Meaning) == "" {
					line.Uses[j].Meaning = "-"
				}
			}
		}
	}
	if err := p.Validate(); err != nil {
		return p, err
	}
	// Draft titles are discarded before publication. Imports have no editorial pass.
	if len(p.Lines) > 20 || (!draftMode && !contains(p.Title, unicode.Hangul)) {
		return p, errors.New("expected a Korean title and at most 20 lines")
	}
	for i, l := range p.Lines {
		validSource := p.Lang == "en" && contains(l.Text, unicode.Latin) || p.Lang == "ja" && contains(l.Text, unicode.Hiragana, unicode.Katakana, unicode.Han)
		validDisplay := contains(l.Translation, unicode.Hangul) && (p.Lang != "ja" || kanaReading(l.Reading))
		if !validSource || (!sourceOnly && !validDisplay) {
			return p, fmt.Errorf("line %d: check original, Korean translation and Japanese reading", i)
		}
		for _, u := range l.Uses {
			if err := checkUsageBoundary(ctx, lexicon, p.Lang, l.Text, u); err != nil {
				return p, fmt.Errorf("line %d: %w", i, err)
			}
			if !sourceOnly && !contains(u.Meaning, unicode.Hangul) {
				return p, fmt.Errorf("line %d: Korean meaning required", i)
			}
			valid, err := database.ValidSurface(ctx, lexicon, p.Lang, u.Sense, u.Lemma, u.Surface)
			if err != nil {
				return p, fmt.Errorf("%w: line %d: sense %q: %w", errLexicon, i, u.Sense, err)
			}
			if !valid {
				return p, fmt.Errorf("line %d: dictionary cannot verify %q as %q for sense %q", i, u.Surface, u.Lemma, u.Sense)
			}
		}
	}
	return p, nil
}
