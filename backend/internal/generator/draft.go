package generator

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf16"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// ParseDraft fills in missing ACP offsets only when the surface occurs once.
// Imports use Parse and always require explicit offsets.
func ParseDraft(ctx context.Context, lexicon *sql.DB, raw string, lang string) (wire.Practice, error) {
	if lang != "en" && lang != "ja" {
		return wire.Practice{}, errors.New("expected en or ja")
	}
	return parse(ctx, lexicon, bytes.NewBufferString(raw), lang, legacyDraft)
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

// Only new writing tasks provide contextual quotes. Preserve explicit
// offsets, imported content and old pending drafts verbatim.
func resolveExcerpt(ctx context.Context, lex *sql.DB, lang string, u wire.Usage) (string, error) {
	valid, err := database.ValidSurface(ctx, lex, lang, u.Sense, u.Lemma, u.Surface)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errLexicon, err)
	}
	if valid {
		return u.Surface, nil
	}
	form, err := database.ExcerptForm(ctx, lex, lang, u.Sense, u.Lemma, u.Surface)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errLexicon, err)
	}
	if form == "" {
		return "", fmt.Errorf("no registered form of %q at the start of %q for sense %q", u.Lemma, u.Surface, u.Sense)
	}
	return form, nil
}

// Infer from the original quote only. A registered prefix may narrow a
// contextual quote, but a discontinuous expression cannot become a span.
func inferUsage(ctx context.Context, lex *sql.DB, lang, text string, u wire.Usage, kind inputKind) (wire.Usage, error) {
	start, end, err := uniqueSurfaceRange(text, u.Surface)
	if err != nil {
		return u, err
	}
	u.Start, u.End = start, end
	if kind != plannedDialogue {
		return u, nil
	}
	surface, err := resolveExcerpt(ctx, lex, lang, u)
	if err != nil {
		return u, err
	}
	u.Surface = surface
	u.End = start + len(utf16.Encode([]rune(surface)))
	return u, checkUsageBoundary(ctx, lex, lang, text, u)
}
