package generator

import (
	"context"
	"database/sql"
	"fmt"
	"unicode/utf16"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// checkUsageBoundary runs after wire validation has checked the UTF-16 range.
func checkUsageBoundary(ctx context.Context, lex *sql.DB, lang, text string, u wire.Usage) error {
	if lang == "en" && !englishUsageBoundary(text, u.Start, u.End) {
		return fmt.Errorf("expression %q cuts through an English word", u.Surface)
	}
	if lang != "ja" {
		return nil
	}
	units := utf16.Encode([]rune(text))
	if u.End < 0 || u.End > len(units) {
		return fmt.Errorf("invalid usage range for %q", u.Surface)
	}
	following := string(utf16.Decode(units[u.End:]))
	clipped, err := database.JapaneseVerbContinuation(ctx, lex, u.Surface, following)
	if err != nil {
		return fmt.Errorf("%w: verify Japanese usage boundary: %w", errLexicon, err)
	}
	if clipped {
		return fmt.Errorf("expression %q ends inside a Japanese verb inflection", u.Surface)
	}
	return nil
}
