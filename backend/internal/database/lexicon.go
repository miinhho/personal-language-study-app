package database

import (
	"context"
	"database/sql"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/miinhho/personal-language-study-app/backend/internal/lexicon"
	"golang.org/x/text/unicode/norm"
)

// Drive the join from matching IDs. An outer IN subquery scans hundreds of
// thousands of unrelated senses for each lookup.
const matchCTE = `WITH matches(id,priority) AS (
    SELECT ?2,0
    UNION ALL SELECT id,1 FROM senses WHERE lang=?1 AND lemma IN (?2,?3)
    UNION ALL SELECT sense,2 FROM forms WHERE lemma IN (?2,?3)
`

// Derived Japanese forms are useful fallbacks, but an independently authored
// word or its direct inflection should rank first.
const japaneseMatchCTE = `WITH matches(id,priority) AS (
    SELECT ?2,0
    UNION ALL SELECT id,1 FROM senses WHERE lang=?1 AND lemma IN (?2,?3)
    UNION ALL SELECT sense,CASE WHEN ordinal<0 THEN 3 ELSE 2 END FROM forms WHERE lemma IN (?2,?3)
`

const matchSelect = `)
SELECT s.id,s.lemma,s.gloss,s.reading,`

const lemmaMatches = matchCTE + matchSelect

// Only a generated polite form belonging to a verb can establish a stem.
// This keeps nouns and authored expressions ending in ます out of the match.
const stemMatches = `
    UNION ALL SELECT f.sense,4 FROM forms f JOIN usage_hints h ON h.sense=f.sense
    WHERE ?1='ja' AND length(?2)>0 AND f.lemma=?2||'ます' AND f.ordinal=0
      AND (lower(h.part_of_speech) LIKE '% verb%' OR lower(h.part_of_speech) LIKE 'verb%')
`

func hasStemIndex(ctx context.Context, db *sql.DB, lang string) (bool, error) {
	if lang != "ja" {
		return false, nil
	}
	var available bool
	err := db.QueryRowContext(ctx, `SELECT
        EXISTS(SELECT 1 FROM pragma_table_info('forms') WHERE name='ordinal') AND
        EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='usage_hints')`).Scan(&available)
	return available, err
}

func matchingSQL(ctx context.Context, db *sql.DB, lang string) (string, error) {
	available, err := hasStemIndex(ctx, db, lang)
	if err != nil {
		return "", err
	}
	if available {
		return japaneseMatchCTE + stemMatches + matchSelect, nil
	}
	return lemmaMatches, nil
}

const lemmaOrder = `
FROM matches m CROSS JOIN senses s ON s.id=m.id
WHERE s.lang=?1 GROUP BY s.id
ORDER BY min(m.priority),s.lemma=?2 DESC,s.id`

// Prefer a Japanese reading or written spelling over an unrelated generated
// alias. The original sense ordinal is useful when several senses share it.
// Older dictionaries and small fixtures may lack the ordinal column.
func matchOrder(ctx context.Context, db *sql.DB, lang, term string) (string, error) {
	if lang != "ja" {
		return lemmaOrder, nil
	}
	var ordinal bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM pragma_table_info('forms') WHERE name='ordinal')").Scan(&ordinal); err != nil {
		return "", err
	}
	order := strings.TrimSuffix(lemmaOrder, ",s.id")
	order += ",s.reading=?2 DESC"
	if first, _ := utf8.DecodeRuneInString(term); unicode.Is(unicode.Han, first) {
		// A written inflection is more likely to refer to a lemma sharing
		// its initial kanji than to a homophonic kana-only lemma.
		order += ",instr(s.lemma,substr(?2,1,1))>0 DESC"
	}
	if ordinal {
		order += `,coalesce((SELECT min(f.ordinal) FROM forms f
			WHERE f.lemma=s.lemma AND f.sense=s.id AND f.ordinal>0),2147483647)`
	}
	return order + ",s.id", nil
}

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
	if term == "" {
		return false, nil
	}
	lower := folded(lang, term)
	if lower == folded(lang, lemma) {
		return true, nil
	}
	err = db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM forms WHERE lemma IN (?,?) AND sense=?)", term, lower, sense).Scan(&valid)
	if err != nil || valid {
		return valid, err
	}
	available, err := hasStemIndex(ctx, db, lang)
	if err != nil || !available {
		return false, err
	}
	err = db.QueryRowContext(ctx, `SELECT EXISTS(
        SELECT 1 FROM forms f JOIN usage_hints h ON h.sense=f.sense
        WHERE f.lemma=? AND f.sense=? AND f.ordinal=0
          AND (lower(h.part_of_speech) LIKE '% verb%' OR lower(h.part_of_speech) LIKE 'verb%')
    )`, term+"ます", sense).Scan(&valid)
	return valid, err
}

func RelatedSenses(ctx context.Context, db *sql.DB, lang, id string, offset int) ([]lexicon.Sense, error) {
	return scanSenses(db.QueryContext(ctx, `SELECT s.id,s.lemma,s.gloss,s.reading,r.kind,r.score
 FROM relations r JOIN senses s ON s.id=r.target JOIN senses src ON src.id=r.source
 WHERE s.lang=?1 AND src.lang=?1 AND r.source=?2 ORDER BY r.score DESC,s.id,r.kind LIMIT 50 OFFSET ?3`, lang, id, offset))
}

// SenseSynonyms returns a small set of explicit same-language synonym lemmas
// for one sense. Older dictionaries may omit the relations table.
func SenseSynonyms(ctx context.Context, db *sql.DB, lang, id string) ([]string, error) {
	var available bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='relations')`).Scan(&available)
	if err != nil || !available {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT DISTINCT s.lemma FROM relations r
		JOIN senses s ON s.id=r.target JOIN senses src ON src.id=r.source
		WHERE r.source=? AND r.kind='synonym' AND s.lang=? AND src.lang=? AND s.lemma<>src.lemma
		ORDER BY s.lemma LIMIT 3`, id, lang, lang)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []string
	for rows.Next() {
		var lemma string
		if err := rows.Scan(&lemma); err != nil {
			return nil, err
		}
		result = append(result, lemma)
	}
	return result, rows.Err()
}

func LemmaSenses(ctx context.Context, db *sql.DB, lang, lemma string, offset int) ([]lexicon.Sense, error) {
	matches, err := matchingSQL(ctx, db, lang)
	if err != nil {
		return nil, err
	}
	order, err := matchOrder(ctx, db, lang, lemma)
	if err != nil {
		return nil, err
	}
	return scanSenses(db.QueryContext(ctx, matches+`'',0`+order+` LIMIT 50 OFFSET ?4`,
		lang, lemma, folded(lang, lemma), offset))
}

func senseQuery(ctx context.Context, db *sql.DB) (string, error) {
	// Older dictionaries omit usage hints.
	var hints bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='usage_hints')").Scan(&hints); err != nil {
		return "", err
	}
	if hints {
		return `SELECT id,lemma,gloss,reading,coalesce(part_of_speech,''),coalesce(register_note,''),coalesce(synset_example,'')
        FROM senses LEFT JOIN usage_hints ON sense=id WHERE lang=?`, nil
	}
	return "SELECT id,lemma,gloss,reading,'','','' FROM senses WHERE lang=?", nil
}

func scanContext(row interface{ Scan(...any) error }) (lexicon.UsageContext, error) {
	var c lexicon.UsageContext
	s := &c.Target
	err := row.Scan(&s.ID, &s.Lemma, &s.Gloss, &s.Reading, &c.PartOfSpeech, &c.RegisterNote, &c.SynsetExample)
	return c, err
}

// ReviewSenses returns competing meanings independent of the author's choice.
// Bound each lemma in the prompt; the reviewer can page through more via lookup.
func ReviewSenses(ctx context.Context, db *sql.DB, lang, lemma string) ([]lexicon.UsageContext, error) {
	query, err := senseQuery(ctx, db)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, query+" AND lemma=? ORDER BY id LIMIT 20", lang, lemma)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []lexicon.UsageContext
	for rows.Next() {
		c, err := scanContext(rows)
		if err != nil {
			return nil, err
		}
		if c.Target.Gloss != "" {
			result = append(result, c)
		}
	}
	return result, rows.Err()
}

func SenseContext(ctx context.Context, db *sql.DB, lang, id string) (lexicon.UsageContext, error) {
	query, err := senseQuery(ctx, db)
	if err != nil {
		return lexicon.UsageContext{}, err
	}
	return scanContext(db.QueryRowContext(ctx, query+" AND id=?", lang, id))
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
	// An inflection can match several senses. Rank considers all distinct
	// same-language cue senses, taking the best similarity for each candidate.
	rows, err := db.QueryContext(ctx, `WITH cue(id) AS (
	    SELECT ?2 UNION SELECT id FROM senses WHERE lang=?1 AND lemma IN (?2,?3)
	    UNION SELECT sense FROM forms WHERE lemma IN (?2,?3)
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
	matches, err := matchingSQL(ctx, db, lang)
	if err != nil {
		return nil, err
	}
	order, err := matchOrder(ctx, db, lang, lemma)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, matches+`(SELECT vector FROM embeddings WHERE sense=s.id)`+order,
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
