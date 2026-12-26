package generator

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf16"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// ParseDraft fills in missing ACP offsets only when the surface occurs once.
// Imports use Parse and always require explicit offsets.
func ParseDraft(ctx context.Context, lexicon *sql.DB, raw string, lang string) (wire.Practice, error) {
	if lang != "en" && lang != "ja" {
		return wire.Practice{}, errors.New("expected en or ja")
	}
	return parse(ctx, lexicon, bytes.NewBufferString(raw), lang, true)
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
