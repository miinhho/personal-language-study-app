package learner

import (
	"context"
	"database/sql"
	"errors"
)

// A histogram includes practices with no saves. The mean is undefined when
// there are no completed practices in the selected language.
type PerPractice struct {
	Total     int         `json:"total"`
	Mean      *float64    `json:"mean"`
	Histogram map[int]int `json:"histogram"`
}

func (m *PerPractice) add(n int) {
	m.Total += n
	m.Histogram[n]++
}

type Reviews struct {
	CollectedCards int      `json:"collectedCards"`
	First          [4]int   `json:"firstRatings"`
	Repeat         [4]int   `json:"repeatRatings"`
	TimedFirst     int      `json:"timedFirst"`
	MeanSeconds    *float64 `json:"meanSecondsToFirstRating"`
}

type LearningReport struct {
	Lang              string      `json:"lang"`
	Completed         int         `json:"completedPractices"`
	Words             PerPractice `json:"words"`
	Chunks            PerPractice `json:"chunks"`
	Manual            PerPractice `json:"manual"`
	Expressions       PerPractice `json:"expressions"`
	Kanji             PerPractice `json:"kanji"`
	KanjiSources      int         `json:"kanjiSources"`
	KanjiSourcePairs  int         `json:"kanjiSourcePairs"`
	ExpressionReviews Reviews     `json:"allExpressionReviews"`
	KanjiReviews      Reviews     `json:"allKanjiReviews"`
}

// LearningStats reads one snapshot. A grade belongs to a card, not to one of
// its possibly many examples, so review counts cover the entire language.
func LearningStats(ctx context.Context, db *sql.DB, lang string) (LearningReport, error) {
	var report LearningReport
	if lang != "en" && lang != "ja" {
		return report, errors.New("invalid language")
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return report, err
	}
	defer tx.Rollback()
	report.Lang = lang
	if err := report.collections(ctx, tx); err != nil {
		return LearningReport{}, err
	}
	if err := report.reviews(ctx, tx); err != nil {
		return LearningReport{}, err
	}
	return report, nil
}

// Use the last progress snapshot, including undo. Count kanji independently
// of word saves. Several glyphs can come from one occurrence and the same
// glyph can be saved against different occurrences in a single practice.
const collectionsQuery = EventHistory + `, progress AS (
    SELECT e.practice,json_extract(e.payload,'$.progress.completedAt') AS completed,
           row_number() OVER (PARTITION BY e.practice ORDER BY h.epoch DESC,h.seq DESC,h.occurred_at DESC,h.id DESC) AS rn
    FROM history h JOIN events e ON e.id=h.id
    WHERE e.lang=?1 AND e.kind IN ('open','position','bookmark','play','repeat','completion')
), saves AS (
    SELECT practice,word,
           CASE WHEN json_extract(payload,'$.kanji.glyph') IS NOT NULL THEN 'kanji'
                WHEN json_extract(payload,'$.source.usage.sense') GLOB 'chunk:*' THEN 'chunk'
                WHEN json_extract(payload,'$.source.usage.sense') GLOB 'manual:*' THEN 'manual'
                ELSE 'word' END AS category,
           json_extract(payload,'$.source.line','$.source.usage.start','$.source.usage.end') AS source
    FROM events WHERE lang=?1 AND kind='collect'
)
SELECT count(DISTINCT word) FILTER (WHERE category='word'),
       count(DISTINCT word) FILTER (WHERE category='chunk'),
       count(DISTINCT word) FILTER (WHERE category='manual'),
       count(DISTINCT word) FILTER (WHERE category='kanji'),
       count(DISTINCT source) FILTER (WHERE category='kanji'),
       count(DISTINCT json_array(source,word)) FILTER (WHERE category='kanji')
FROM practices p JOIN progress g ON g.practice=p.id LEFT JOIN saves s ON s.practice=p.id
WHERE p.lang=?1 AND g.rn=1 AND g.completed IS NOT NULL
GROUP BY p.id`

func (r *LearningReport) collections(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, collectionsQuery, r.Lang)
	if err != nil {
		return err
	}
	defer rows.Close()
	metrics := []*PerPractice{&r.Words, &r.Chunks, &r.Manual, &r.Expressions, &r.Kanji}
	for _, m := range metrics {
		m.Histogram = make(map[int]int)
	}
	for rows.Next() {
		var words, chunks, manual, kanji, sources, pairs int
		if err := rows.Scan(&words, &chunks, &manual, &kanji, &sources, &pairs); err != nil {
			return err
		}
		r.Completed++
		r.Words.add(words)
		r.Chunks.add(chunks)
		r.Manual.add(manual)
		r.Expressions.add(words + chunks + manual)
		r.Kanji.add(kanji)
		r.KanjiSources += sources
		r.KanjiSourcePairs += pairs
	}
	if r.Completed > 0 {
		for _, m := range metrics {
			mean := float64(m.Total) / float64(r.Completed)
			m.Mean = &mean
		}
	}
	return rows.Err()
}

const reviewsQuery = EventHistory + `, actions AS (
    SELECT e.word,e.kind,e.occurred_at,
           json_extract(e.payload,'$.kanji.glyph') IS NOT NULL AS kanji,
           json_extract(e.payload,'$.rating') AS rating,
           row_number() OVER (PARTITION BY e.word,e.kind ORDER BY h.epoch,h.seq,h.occurred_at,h.id) AS rn
    FROM history h JOIN events e ON e.id=h.id
    WHERE e.lang=?1 AND e.kind IN ('collect','grade')
)
SELECT c.kanji,count(DISTINCT c.word),
       count(*) FILTER (WHERE g.rn=1 AND g.occurred_at>=c.occurred_at),
       avg((g.occurred_at-c.occurred_at)/1000.0) FILTER (WHERE g.rn=1 AND g.occurred_at>=c.occurred_at),
       count(*) FILTER (WHERE g.rn=1 AND g.rating=1),count(*) FILTER (WHERE g.rn=1 AND g.rating=2),
       count(*) FILTER (WHERE g.rn=1 AND g.rating=3),count(*) FILTER (WHERE g.rn=1 AND g.rating=4),
       count(*) FILTER (WHERE g.rn>1 AND g.rating=1),count(*) FILTER (WHERE g.rn>1 AND g.rating=2),
       count(*) FILTER (WHERE g.rn>1 AND g.rating=3),count(*) FILTER (WHERE g.rn>1 AND g.rating=4)
FROM actions c LEFT JOIN actions g ON g.word=c.word AND g.kind='grade'
WHERE c.kind='collect' AND c.rn=1 GROUP BY c.kanji`

func (r *LearningReport) reviews(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, reviewsQuery, r.Lang)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var kanji bool
		var v Reviews
		if err := rows.Scan(&kanji, &v.CollectedCards, &v.TimedFirst, &v.MeanSeconds,
			&v.First[0], &v.First[1], &v.First[2], &v.First[3],
			&v.Repeat[0], &v.Repeat[1], &v.Repeat[2], &v.Repeat[3]); err != nil {
			return err
		}
		if kanji {
			r.KanjiReviews = v
		} else {
			r.ExpressionReviews = v
		}
	}
	return rows.Err()
}
