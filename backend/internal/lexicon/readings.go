package lexicon

import (
	"context"
	"database/sql"
)

// WrittenReading returns evidence for a whole Japanese spelling only. A
// canonical sense reading is not necessarily valid for its other spellings.
// Old databases that lack the authored spelling pairs cannot supply evidence.
func WrittenReading(ctx context.Context, db *sql.DB, spelling, nextKana string) (string, error) {
	var available, hints bool
	err := db.QueryRowContext(ctx, `SELECT count(*)=2,
		EXISTS (SELECT 1 FROM pragma_table_info('usage_hints') WHERE name='part_of_speech')
		FROM pragma_table_info('forms') WHERE name IN ('ordinal','reading')`).Scan(&available, &hints)
	if err != nil || !available {
		return "", err
	}
	// The kanji run may be just the start of a longer word with okurigana.
	// Include generated forms in the prefix check but never as reading evidence.
	query := `SELECT min(f.reading)
		FROM forms f JOIN senses s ON s.id=f.sense
		WHERE f.lemma=?1 AND s.lang='ja' AND f.ordinal>0
		HAVING count(DISTINCT f.reading)=1 AND (?2='' OR NOT EXISTS(
			SELECT 1 FROM forms WHERE lemma>=?1||?2 AND lemma<?1||?2||char(1114111)
		))`
	// A kanji numeral followed by a counter can have conversational readings
	// absent from the combined headword. Use the numeral's own POS as evidence.
	if hints {
		query += ` AND NOT EXISTS(
			SELECT 1 FROM forms n JOIN usage_hints h ON h.sense=n.sense
			WHERE n.lemma=substr(?1,1,1) AND n.ordinal>0 AND h.part_of_speech LIKE '%numeric%'
		)`
	}
	var reading string
	err = db.QueryRowContext(ctx, query, spelling, nextKana).Scan(&reading)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return reading, err
}
