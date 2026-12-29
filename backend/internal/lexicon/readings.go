package lexicon

import (
	"context"
	"database/sql"
)

// Numeric headwords (e.g. ７時 for 七時) admit conversational variants.
// A numeral in the surface alone says nothing about words like 一緒.
const nonNumeric = `max(s.lemma GLOB '[0-9０-９]*')=0`

// SenseReading returns a single attested reading, if any. Derived aliases
// and counters with context-dependent sound changes are not evidence.
func SenseReading(ctx context.Context, db *sql.DB, surface, sense string) (string, error) {
	const query = `SELECT min(f.reading)
		FROM forms f JOIN senses s ON s.id=f.sense LEFT JOIN usage_hints h ON h.sense=f.sense
		WHERE f.lemma=?1 AND f.sense=?2 AND f.ordinal>0 AND f.reading<>''
		AND coalesce(h.part_of_speech,'') NOT LIKE '%numeric%'
		AND coalesce(h.part_of_speech,'') NOT LIKE '%counter%'
		HAVING count(DISTINCT f.reading)=1 AND ` + nonNumeric
	var reading string
	err := db.QueryRowContext(ctx, query, LookupTerm(surface), sense).Scan(&reading)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return reading, err
}

// WrittenReading returns evidence for a whole Japanese spelling only. A
// canonical sense reading is not necessarily valid for its other spellings.
func WrittenReading(ctx context.Context, db *sql.DB, spelling, nextKana string) (string, error) {
	// The kanji run may be just the start of a longer word with okurigana.
	// Include generated forms in the prefix check but never as reading evidence.
	const query = `SELECT min(f.reading)
		FROM forms f JOIN senses s ON s.id=f.sense
		WHERE f.lemma=?1 AND s.lang='ja' AND f.ordinal>0
		HAVING count(DISTINCT f.reading)=1 AND (?2='' OR NOT EXISTS(
			SELECT 1 FROM forms WHERE lemma>=?1||?2 AND lemma<?1||?2||char(1114111)
		)) AND ` + nonNumeric
	var reading string
	err := db.QueryRowContext(ctx, query, spelling, nextKana).Scan(&reading)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return reading, err
}
