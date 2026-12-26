package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"
)

// JapaneseVerbContinuation reports whether surface ends inside a registered
// inflection of a verb whose polite stem is exactly surface. A longer spelling
// alone is insufficient because Japanese nouns and particles have no spaces.
// Following is the text immediately after the annotated surface.
func JapaneseVerbContinuation(ctx context.Context, db *sql.DB, surface, following string) (bool, error) {
	first, _ := utf8.DecodeRuneInString(following)
	if surface == "" || !unicode.Is(unicode.Hiragana, first) {
		return false, nil
	}
	available, err := hasStemIndex(ctx, db, "ja")
	if err != nil || !available {
		return false, err
	}
	// Registered inflections may be followed by particles or auxiliaries. Only
	// inspect bounded prefixes, and require the same verb sense to own both the
	// polite-stem evidence and the longer inflection.
	forms := make([]string, 0, 16)
	for end := range following {
		if end > 0 && utf8.RuneCountInString(following[:end]) >= 16 {
			break
		}
		if end > 0 {
			forms = append(forms, surface+following[:end])
		}
	}
	if utf8.RuneCountInString(following) <= 16 {
		forms = append(forms, surface+following)
	}
	encoded, err := json.Marshal(forms)
	if err != nil {
		return false, err
	}
	// てしまう and でしまう commonly contract to ちゃう and じゃう.
	// The contracted spelling need not be in the dictionary. Require the
	// corresponding registered te/de form of a verb before treating it as
	// inflection evidence. In particular, a bare noun followed by じゃ is
	// not sufficient.
	contracted := ""
	for _, c := range []struct{ prefix, ending string }{{"ちゃ", "て"}, {"じゃ", "で"}} {
		if !strings.HasPrefix(following, c.prefix) {
			continue
		}
		rest := strings.TrimPrefix(following, c.prefix)
		for _, ending := range []string{"う", "っ", "い", "わ", "え", "お"} {
			if strings.HasPrefix(rest, ending) {
				contracted = surface + c.ending
				break
			}
		}
	}
	var found bool
	err = db.QueryRowContext(ctx, `SELECT EXISTS(
        SELECT 1 FROM forms f JOIN senses s ON s.id=f.sense JOIN usage_hints h ON h.sense=f.sense
        WHERE f.ordinal IN (0,-1) AND s.lang='ja'
          AND (lower(h.part_of_speech) LIKE '% verb%' OR lower(h.part_of_speech) LIKE 'verb%')
          AND ((f.lemma IN (SELECT value FROM json_each(?))
                AND EXISTS(SELECT 1 FROM forms stem WHERE stem.lemma=? AND stem.sense=f.sense AND stem.ordinal IN (0,-1)))
               OR (?<>'' AND f.lemma=?))
    )`, string(encoded), surface+"ます", contracted, contracted).Scan(&found)
	return found, err
}
