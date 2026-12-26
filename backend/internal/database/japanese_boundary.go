package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// JapaneseVerbContinuation reports whether surface ends inside a registered
// inflection of a verb whose polite stem is exactly surface. A longer spelling
// alone is insufficient because Japanese nouns and particles have no spaces.
// Following is the text immediately after the annotated surface.
func JapaneseVerbContinuation(ctx context.Context, db *sql.DB, surface, following string) (bool, error) {
	available, err := hasStemIndex(ctx, db, "ja")
	if err != nil || !available || surface == "" || following == "" {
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
	var found bool
	err = db.QueryRowContext(ctx, `SELECT EXISTS(
        SELECT 1 FROM forms f JOIN senses s ON s.id=f.sense JOIN usage_hints h ON h.sense=f.sense
        WHERE f.lemma IN (SELECT value FROM json_each(?)) AND f.ordinal=0 AND s.lang='ja'
          AND (lower(h.part_of_speech) LIKE '% verb%' OR lower(h.part_of_speech) LIKE 'verb%')
          AND EXISTS(SELECT 1 FROM forms stem WHERE stem.lemma=? AND stem.sense=f.sense AND stem.ordinal=0)
    )`, string(encoded), surface+"ます").Scan(&found)
	if err != nil || found || !strings.HasPrefix(following, "れば") {
		return found, err
	}
	// JMdict's generated aliases do not include the ichidan conditional.
	// Derive it only when both the dictionary form and polite form identify
	// the same registered ichidan verb.
	err = db.QueryRowContext(ctx, `SELECT EXISTS(
        SELECT 1 FROM forms base JOIN senses s ON s.id=base.sense JOIN usage_hints h ON h.sense=base.sense
        WHERE base.lemma=? AND s.lang='ja' AND lower(h.part_of_speech) LIKE '%ichidan verb%'
          AND EXISTS(SELECT 1 FROM forms stem WHERE stem.lemma=? AND stem.sense=base.sense AND stem.ordinal=0)
    )`, surface+"る", surface+"ます").Scan(&found)
	return found, err
}
