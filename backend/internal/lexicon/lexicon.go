package lexicon

import (
	"context"
	"database/sql"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Lookup and validation share exactly the same spelling evidence. The
// explicit sense-ID shortcut is available only to dictionary queries.
// Authored spellings and direct forms outrank potentials (-1) and stems (-2).
const surfaceMatches = `
    SELECT id,1 FROM senses WHERE lang=?1 AND lemma IN (?2,?3)
    UNION ALL SELECT sense,2-min(ordinal,0) FROM forms WHERE lemma IN (?2,?3)`

const matches = `WITH matches(id,priority) AS (SELECT id,0 FROM senses WHERE public_id=?2 UNION ALL ` + surfaceMatches + `)`

const matchSelect = `
SELECT s.public_id,s.lemma,s.gloss,s.reading,coalesce(h.part_of_speech,''),`

const lemmaOrder = `
FROM matches m CROSS JOIN senses s ON s.id=m.id
LEFT JOIN usage_hints h ON h.sense=s.id
WHERE s.lang=?1 GROUP BY s.id
ORDER BY min(m.priority),s.lemma=?2 DESC,s.public_id`

// Prefer a Japanese reading or written spelling over an unrelated generated
// alias. The original sense ordinal is useful when several senses share it.
func matchOrder(lang, term string) string {
	if lang != "ja" {
		return lemmaOrder
	}
	order := strings.TrimSuffix(lemmaOrder, ",s.public_id")
	order += ",s.reading=?2 DESC"
	if first, _ := utf8.DecodeRuneInString(term); unicode.Is(unicode.Han, first) {
		// A written inflection is more likely to refer to a lemma sharing
		// its initial kanji than to a homophonic kana-only lemma.
		order += ",instr(s.lemma,substr(?2,1,1))>0 DESC"
	}

	order += `,coalesce((SELECT min(f.ordinal) FROM forms f
			WHERE f.lemma=s.lemma AND f.sense=s.id AND f.ordinal>0),2147483647)`
	return order + ",s.public_id"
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
	term := LookupTerm(surface)
	if term == "" {
		return false, nil
	}
	var valid bool
	err := db.QueryRowContext(ctx, `WITH candidates(id,priority) AS (`+surfaceMatches+`)
 SELECT EXISTS(SELECT 1 FROM senses WHERE public_id=?4 AND lang=?1 AND lemma=?5
 AND id IN (SELECT id FROM candidates))`, lang, term, folded(lang, term), sense, lemma).Scan(&valid)
	return valid, err
}

// ResolveGloss binds an exact dictionary definition to the quoted form.
// Multiple spellings of one sense are fine, but two matching IDs are ambiguous.
func ResolveGloss(ctx context.Context, db *sql.DB, lang, surface, gloss string) (Sense, error) {
	term := LookupTerm(surface)
	if term == "" {
		return Sense{}, sql.ErrNoRows
	}
	const query = `WITH candidates(id,priority) AS (` + surfaceMatches + `)` + matchSelect + `'',0
 FROM candidates c CROSS JOIN senses s ON s.id=c.id
 LEFT JOIN usage_hints h ON h.sense=s.id
 WHERE s.lang=?1 AND s.gloss=?4 GROUP BY s.id LIMIT 2`
	hits, err := scanSenses(db.QueryContext(ctx, query, lang, term, folded(lang, term), gloss))
	if err != nil {
		return Sense{}, err
	}
	if len(hits) != 1 {
		return Sense{}, sql.ErrNoRows
	}
	return hits[0], nil
}

func RelatedSenses(ctx context.Context, db *sql.DB, lang, id string, offset int) ([]Sense, error) {
	// Rank by the original external identifiers before loading usage hints.
	const query = `WITH page AS (
 SELECT s.id,s.public_id,s.lemma,s.gloss,s.reading,k.name,r.score_scaled
 FROM senses src CROSS JOIN relations r ON r.source=src.id
 CROSS JOIN senses s ON s.id=r.target CROSS JOIN relation_kinds k ON k.id=r.kind
 WHERE src.public_id=?2 AND src.lang=?1 AND s.lang=?1
 ORDER BY r.score_scaled DESC,s.public_id,k.name LIMIT 50 OFFSET ?3
)` + matchSelect + `s.name,s.score_scaled/16777216.0
 FROM page s LEFT JOIN usage_hints h ON h.sense=s.id
 ORDER BY s.score_scaled DESC,s.public_id,s.name`
	return scanSenses(db.QueryContext(ctx, query, lang, id, offset))
}

func LemmaSenses(ctx context.Context, db *sql.DB, lang, lemma string, offset int) ([]Sense, error) {
	order := matchOrder(lang, lemma)
	return scanSenses(db.QueryContext(ctx, matches+matchSelect+`'',0`+order+` LIMIT 50 OFFSET ?4`,
		lang, lemma, folded(lang, lemma), offset))
}

func SenseContext(ctx context.Context, db *sql.DB, lang, id string) (UsageContext, error) {
	var c UsageContext
	s := &c.Target
	err := db.QueryRowContext(ctx, matchSelect+`coalesce(h.register_note,''),coalesce(h.synset_example,'')
        FROM senses s LEFT JOIN usage_hints h ON h.sense=s.id WHERE s.lang=? AND s.public_id=?`, lang, id).
		Scan(&s.ID, &s.Lemma, &s.Gloss, &s.Reading, &s.PartOfSpeech, &c.RegisterNote, &c.SynsetExample)
	return c, err
}

func scanSenses(rows *sql.Rows, err error) ([]Sense, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Sense{}
	for rows.Next() {
		var s Sense
		if err := rows.Scan(&s.ID, &s.Lemma, &s.Gloss, &s.Reading, &s.PartOfSpeech, &s.Relation, &s.Score); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

func CueVectors(ctx context.Context, db *sql.DB, lang, cue string) ([][]byte, error) {
	// An inflection can match several senses. Rank considers all distinct
	// same-language cue senses, taking the best similarity for each candidate.
	rows, err := db.QueryContext(ctx, matches+`
	SELECT e.vector FROM matches m CROSS JOIN senses s ON s.id=m.id
	CROSS JOIN embeddings e ON e.sense=s.id WHERE s.lang=?1 GROUP BY s.id`, lang, cue, folded(lang, cue))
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

func Candidates(ctx context.Context, db *sql.DB, lang, lemma string) ([]Candidate, error) {
	order := matchOrder(lang, lemma)
	rows, err := db.QueryContext(ctx, matches+matchSelect+`(SELECT vector FROM embeddings WHERE sense=s.id)`+order,
		lang, lemma, folded(lang, lemma))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var hits []Candidate
	for rows.Next() {
		var s Sense
		var blob []byte
		if err := rows.Scan(&s.ID, &s.Lemma, &s.Gloss, &s.Reading, &s.PartOfSpeech, &blob); err != nil {
			return nil, err
		}

		hits = append(hits, Candidate{Sense: s, Vector: blob})
	}
	return hits, rows.Err()
}
