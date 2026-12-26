package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ExcerptForm anchors a generated quote at its first character. Only the
// longest registered prefix is eligible. A competing longer entry must not
// be silently shortened to satisfy the requested sense.
// The caller still checks word boundaries and the exact sense in context.
func ExcerptForm(ctx context.Context, db *sql.DB, lang, id, lemma, quote string) (string, error) {
	if quote == "" || utf8.RuneCountInString(quote) > 120 {
		return "", nil
	}
	prefixes := make([]string, 0, utf8.RuneCountInString(quote))
	ends := make([]int, 0, cap(prefixes))
	for end, r := range quote {
		if end > 0 && (lang != "en" || !unicode.IsLetter(r)) && strings.TrimSpace(quote[:end]) == quote[:end] {
			prefixes = append(prefixes, folded(lang, LookupTerm(quote[:end])))
			ends = append(ends, end)
		}
	}
	prefixes = append(prefixes, folded(lang, LookupTerm(quote)))
	ends = append(ends, len(quote))
	raw, err := json.Marshal(prefixes)
	if err != nil {
		return "", err
	}
	var pos int
	err = db.QueryRowContext(ctx, `SELECT CAST(j.key AS INTEGER)
 FROM json_each(?1) j
 WHERE EXISTS(SELECT 1 FROM senses s WHERE s.lang=?2 AND s.lemma=j.value)
    OR EXISTS(SELECT 1 FROM forms f JOIN senses s ON s.id=f.sense WHERE f.lemma=j.value AND s.lang=?2)
 ORDER BY CAST(j.key AS INTEGER) DESC LIMIT 1`, string(raw), lang).Scan(&pos)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	form := quote[:ends[pos]]
	ok, err := ValidSurface(ctx, db, lang, id, lemma, form)
	if !ok || err != nil {
		return "", err
	}
	return form, nil
}
