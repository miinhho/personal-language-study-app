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

// ConflictingInflection checks full forms only. The pipeline indexes written
// and spoken inflections separately. A missing kana alias alone proves nothing.
func ConflictingInflection(ctx context.Context, db *sql.DB, surface, sense, kana string) (bool, error) {
	const query = `SELECT EXISTS (
 SELECT 1 FROM forms w JOIN forms k ON k.sense=w.sense AND k.ordinal=w.ordinal
 WHERE w.lemma=?1 AND k.lemma=?3 AND w.ordinal IN (0,-1)
 AND w.sense<>?2
 ) AND EXISTS (SELECT 1 FROM forms WHERE lemma=?1 AND sense=?2 AND ordinal IN (0,-1))
 AND NOT EXISTS (SELECT 1 FROM forms WHERE lemma=?3 AND sense=?2)`
	var conflict bool
	err := db.QueryRowContext(ctx, query, LookupTerm(surface), sense, LookupTerm(kana)).Scan(&conflict)
	return conflict, err
}

// ExtendedStem only examines low-priority continuative aliases. Both the
// written form and its pronunciation must be indexed for the same sense.
// The following kana can include additional words (入れないんですか).
func ExtendedStem(ctx context.Context, db *sql.DB, surface, sense, kana, suffix string) (string, error) {
	const query = `SELECT w.lemma
 FROM forms w JOIN forms k ON k.lemma=?3||substr(w.lemma,length(?1)+1)
   AND k.sense=w.sense AND k.ordinal=w.ordinal
 WHERE EXISTS (SELECT 1 FROM forms WHERE lemma=?1 AND sense=?2 AND ordinal=-2)
   AND w.lemma>?1 AND w.lemma<=?1||?4 AND w.ordinal IN (0,-1)
   AND substr(?1||?4,1,length(w.lemma))=w.lemma
 ORDER BY length(w.lemma) DESC LIMIT 1`
	var full string
	err := db.QueryRowContext(ctx, query, LookupTerm(surface), sense, LookupTerm(kana), suffix).Scan(&full)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return full, err
}
