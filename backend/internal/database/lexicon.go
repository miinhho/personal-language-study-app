package database

import (
	"context"
	"database/sql"
	"strings"

	"github.com/miinhho/personal-language-study-app/backend/internal/lexicon"
	"golang.org/x/text/unicode/norm"
)

// Drive the join from matching IDs. An outer IN subquery scans hundreds of
// thousands of unrelated senses for each lookup.
const lemmaMatches = `WITH matches(id,priority) AS (
    SELECT ?2,0
    UNION ALL SELECT id,1 FROM senses WHERE lang=?1 AND lemma IN (?2,?3)
    UNION ALL SELECT sense,2 FROM forms WHERE lemma IN (?2,?3)
)
SELECT s.id,s.lemma,s.gloss,s.reading,`

const lemmaOrder = `
FROM matches m CROSS JOIN senses s ON s.id=m.id
WHERE s.lang=?1 GROUP BY s.id
ORDER BY min(m.priority),s.lemma=?2 DESC,s.id`

func folded(lang, term string) string {
	if lang == "en" {
		return strings.ToLower(term)
	}
	return term
}

// Match the pipeline's clean() without changing the original dialogue or offsets.
func LookupTerm(s string) string {
	return norm.NFC.String(strings.Join(strings.Fields(s), " "))
}

// ValidSurface checks the exact sense, regardless of lookup page. Unknown
// inflections require a dictionary alias or a different excerpt.
func ValidSurface(ctx context.Context, db *sql.DB, lang, sense, lemma, surface string) (bool, error) {
	var valid bool
	err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM senses WHERE id=? AND lang=? AND lemma=?)", sense, lang, lemma).Scan(&valid)
	if err != nil || !valid {
		return false, err
	}
	term := LookupTerm(surface)
	lower := folded(lang, term)
	if lower == folded(lang, lemma) {
		return true, nil
	}
	err = db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM forms WHERE lemma IN (?,?) AND sense=?)", term, lower, sense).Scan(&valid)
	return valid, err
}

func RelatedSenses(ctx context.Context, db *sql.DB, lang, id string, offset int) ([]lexicon.Sense, error) {
	return scanSenses(db.QueryContext(ctx, `SELECT s.id,s.lemma,s.gloss,s.reading,r.kind,r.score
 FROM relations r JOIN senses s ON s.id=r.target JOIN senses src ON src.id=r.source
 WHERE s.lang=?1 AND src.lang=?1 AND r.source=?2 ORDER BY r.score DESC,s.id,r.kind LIMIT 50 OFFSET ?3`, lang, id, offset))
}

func LemmaSenses(ctx context.Context, db *sql.DB, lang, lemma string, offset int) ([]lexicon.Sense, error) {
	return scanSenses(db.QueryContext(ctx, lemmaMatches+`'',0`+lemmaOrder+` LIMIT 50 OFFSET ?4`,
		lang, lemma, folded(lang, lemma), offset))
}

func SenseContext(ctx context.Context, db *sql.DB, lang, id string) (lexicon.UsageContext, error) {
	var result lexicon.UsageContext
	// Existing dictionaries remain readable until the next local rebuild.
	var hints bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='usage_hints')").Scan(&hints); err != nil {
		return result, err
	}
	query := "SELECT id,lemma,gloss,reading,'','','' FROM senses WHERE lang=? AND id=?"
	if hints {
		query = `SELECT id,lemma,gloss,reading,part_of_speech,register_note,synset_example
		 FROM senses JOIN usage_hints ON sense=id WHERE lang=? AND id=?`
	}
	s := &result.Target
	err := db.QueryRowContext(ctx, query, lang, id).Scan(&s.ID, &s.Lemma, &s.Gloss, &s.Reading,
		&result.PartOfSpeech, &result.RegisterNote, &result.SynsetExample)
	return result, err
}

func scanSenses(rows *sql.Rows, err error) ([]lexicon.Sense, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []lexicon.Sense{}
	for rows.Next() {
		var s lexicon.Sense
		if err := rows.Scan(&s.ID, &s.Lemma, &s.Gloss, &s.Reading, &s.Relation, &s.Score); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

func CueVectors(ctx context.Context, db *sql.DB, lang, cue string) ([][]byte, error) {
	// A dictionary built without neighbors.py still supports normal lookup.
	var available bool
	err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='embeddings')").Scan(&available)
	if err != nil || !available {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `WITH cue(id) AS (
	    SELECT ?2 UNION SELECT id FROM senses WHERE lang=?1 AND lemma IN (?2,?3)
	)
	SELECT e.vector FROM cue c CROSS JOIN senses s ON s.id=c.id
	CROSS JOIN embeddings e ON e.sense=s.id WHERE s.lang=?1`, lang, cue, folded(lang, cue))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cues [][]byte
	for rows.Next() {
		var blob []byte
		if err := rows.Scan(&blob); err != nil {
			return nil, err
		}

		cues = append(cues, blob)
	}
	return cues, rows.Err()
}

func Candidates(ctx context.Context, db *sql.DB, lang, lemma string) ([]lexicon.Candidate, error) {
	rows, err := db.QueryContext(ctx, lemmaMatches+`(SELECT vector FROM embeddings WHERE sense=s.id)`+lemmaOrder,
		lang, lemma, folded(lang, lemma))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var hits []lexicon.Candidate
	for rows.Next() {
		var s lexicon.Sense
		var blob []byte
		if err := rows.Scan(&s.ID, &s.Lemma, &s.Gloss, &s.Reading, &blob); err != nil {
			return nil, err
		}

		hits = append(hits, lexicon.Candidate{Sense: s, Vector: blob})
	}
	return hits, rows.Err()
}
