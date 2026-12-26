package generator

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"unicode/utf16"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// ParseDraft fills in missing ACP offsets only when the surface occurs once.
// All other practice validation is shared with Parse; imports never use this path.
func ParseDraft(ctx context.Context, lexicon *sql.DB, raw string, lang string) (wire.Practice, error) {
	var empty wire.Practice
	if lang != "en" && lang != "ja" {
		return empty, errors.New("expected en or ja")
	}
	if len(raw) > 500_000 {
		return empty, errors.New("practice exceeds 500 KB")
	}
	var draft struct {
		ID        string   `json:"id"`
		Lang      *string  `json:"lang"`
		Title     *string  `json:"title"`
		Category  *string  `json:"category"`
		Situation *string  `json:"situation"`
		CreatedAt int64    `json:"createdAt"`
		Tags      []string `json:"tags"`
		Lines     []struct {
			Mine        *bool   `json:"mine"`
			Text        *string `json:"text"`
			Translation *string `json:"translation"`
			Reading     string  `json:"reading"`
			Uses        []struct {
				Start   jsontext.Value `json:"start"`
				End     jsontext.Value `json:"end"`
				Surface *string        `json:"surface"`
				Lemma   *string        `json:"lemma"`
				Sense   *string        `json:"sense"`
				Meaning *string        `json:"meaning"`
			} `json:"uses"`
		} `json:"lines"`
	}
	if err := json.Unmarshal([]byte(raw), &draft, json.RejectUnknownMembers(true)); err != nil {
		return empty, err
	}
	if draft.Lang == nil || draft.Title == nil || draft.Category == nil || draft.Situation == nil || draft.Lines == nil {
		return empty, errors.New("missing draft metadata or lines")
	}
	p := wire.Practice{ID: draft.ID, Lang: *draft.Lang, Title: *draft.Title, Category: *draft.Category,
		Situation: *draft.Situation, CreatedAt: draft.CreatedAt, Tags: draft.Tags}
	for i, line := range draft.Lines {
		if line.Mine == nil || line.Text == nil || line.Translation == nil || line.Uses == nil {
			return empty, fmt.Errorf("line %d: missing mine, text, translation or uses", i)
		}
		l := wire.Line{Mine: *line.Mine, Text: *line.Text, Translation: *line.Translation, Reading: line.Reading, Uses: []wire.Usage{}}
		for j, use := range line.Uses {
			if use.Surface == nil || use.Lemma == nil || use.Sense == nil || use.Meaning == nil {
				return empty, fmt.Errorf("line %d use %d: missing surface, lemma, sense or meaning", i, j)
			}
			u := wire.Usage{Surface: *use.Surface, Lemma: *use.Lemma, Sense: *use.Sense, Meaning: *use.Meaning}
			switch {
			case use.Start == nil && use.End == nil:
				start, end, err := uniqueSurfaceRange(l.Text, u.Surface)
				if err != nil {
					return empty, fmt.Errorf("line %d use %d: %w", i, j, err)
				}
				u.Start, u.End = start, end
			case use.Start == nil || use.End == nil:
				return empty, fmt.Errorf("line %d use %d: supply both offsets or neither", i, j)
			default:
				if bytes.Equal(bytes.TrimSpace(use.Start), []byte("null")) || bytes.Equal(bytes.TrimSpace(use.End), []byte("null")) {
					return empty, fmt.Errorf("line %d use %d: offsets cannot be null", i, j)
				}
				if err := json.Unmarshal(use.Start, &u.Start); err != nil {
					return empty, fmt.Errorf("line %d use %d start: %w", i, j, err)
				}
				if err := json.Unmarshal(use.End, &u.End); err != nil {
					return empty, fmt.Errorf("line %d use %d end: %w", i, j, err)
				}
			}
			l.Uses = append(l.Uses, u)
		}
		p.Lines = append(p.Lines, l)
	}
	data, err := json.Marshal(p)
	if err != nil {
		return empty, err
	}
	return Parse(ctx, lexicon, bytes.NewReader(data), lang)
}

// Search from the next byte after the first start to detect overlapping matches.
func uniqueSurfaceRange(text, surface string) (int, int, error) {
	if surface == "" {
		return 0, 0, errors.New("empty surface")
	}
	pos := strings.Index(text, surface)
	if pos < 0 {
		return 0, 0, fmt.Errorf("surface %q does not occur in text", surface)
	}
	if strings.Contains(text[pos+1:], surface) {
		return 0, 0, fmt.Errorf("surface %q is ambiguous; supply offsets", surface)
	}
	start := len(utf16.Encode([]rune(text[:pos])))
	return start, start + len(utf16.Encode([]rune(surface))), nil
}
