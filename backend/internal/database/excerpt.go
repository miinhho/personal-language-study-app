package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"
)

// ExcerptForm anchors a generated quote at its first character. Only the
// requested dictionary entry and its registered forms can supply the end.
// The caller still checks word boundaries and the exact sense in context.
func ExcerptForm(ctx context.Context, db *sql.DB, lang, id, lemma, quote string) (string, error) {
	if quote == "" || utf8.RuneCountInString(quote) > 120 {
		return "", nil
	}
	prefixes := make([]string, 0, utf8.RuneCountInString(quote))
	for end := range quote {
		if end > 0 && strings.TrimSpace(quote[:end]) == quote[:end] {
			prefixes = append(prefixes, folded(lang, LookupTerm(quote[:end])))
		}
	}
	if len(prefixes) == 0 {
		return "", nil
	}
	raw, err := json.Marshal(prefixes)
	if err != nil {
		return "", err
	}
	var pos int
	err = db.QueryRowContext(ctx, `SELECT CAST(j.key AS INTEGER)
 FROM json_each(?) j JOIN senses s ON s.id=? AND s.lang=? AND s.lemma=?
 WHERE j.value=? OR EXISTS(SELECT 1 FROM forms f WHERE f.lemma=j.value AND f.sense=s.id)
 ORDER BY CAST(j.key AS INTEGER) DESC LIMIT 1`, string(raw), id, lang, lemma, folded(lang, lemma)).Scan(&pos)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	for end := range quote {
		if end > 0 && folded(lang, LookupTerm(quote[:end])) == prefixes[pos] {
			return quote[:end], nil
		}
	}
	return "", nil
}
