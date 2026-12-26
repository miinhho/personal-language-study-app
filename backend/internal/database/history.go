package database

import (
	"context"
	"database/sql"
)

// A practice can reach the PC through a collect before its open event arrives.
// Keep these contexts separate from stock until the planner compares them.
type ReviewHistory struct {
	Priority     bool
	Sense        string
	Seen, Unread []string
}

type GenerationHistory struct {
	Interest         string
	RecentTitles     []string
	RecentSituations []string
	RecentByCategory map[string][]string
	StockLemmas      []string
	StockSenses      map[string]bool
	UnreadByCategory map[string]int
	Reviews          []ReviewHistory
}

// Count each recently selected dialogue once, regardless of playback loops.
const interest = `WITH recent AS (
    SELECT practice,max(occurred_at) last FROM events
    WHERE lang=?1 AND kind IN ('open','collect','repeat','play','lookup')
    GROUP BY practice ORDER BY last DESC,practice LIMIT 24
)
SELECT substr(s.category,1,100) FROM recent r JOIN practices p ON p.id=r.practice
JOIN situations s ON s.id=p.situation WHERE p.lang=?1
GROUP BY s.category ORDER BY count(*) DESC,max(r.last) DESC,s.category LIMIT 1`

// Assess directions independently, in activity order. Include all contexts
// for each candidate so a renamed category cannot disguise a repeated scene.
const reviewContexts = `WITH learned AS (
    SELECT DISTINCT word,json_extract(payload,'$.source.usage.sense') sense
    FROM events WHERE lang=?1 AND kind='collect'
), grades AS (
    SELECT word,json_extract(payload,'$.rating') rating,json_extract(payload,'$.memory.due') due,
        row_number() OVER (PARTITION BY word,json_extract(payload,'$.direction') ORDER BY occurred_at DESC,id DESC) AS rn
    FROM events WHERE lang=?1 AND kind='grade'
), candidates AS (
    SELECT sense,max(CASE WHEN g.rating<=2 THEN 1 ELSE 0 END) difficult,min(g.due) due, max(g.word IS NOT NULL) priority
    FROM learned l LEFT JOIN grades g ON g.word=l.word AND g.rn=1
    WHERE sense NOT LIKE 'manual:%' AND (g.rating<=2 OR g.due<=?2 OR g.word IS NULL)
    GROUP BY sense
), contexts AS (
    SELECT c.*,p.id,s.description,max(t.mine) learner_turn,
        (SELECT max(e.occurred_at) FROM events e WHERE e.practice=p.id AND e.lang=?1
            AND e.kind IN ('open','collect','lookup','play','repeat')) seen_at
    FROM candidates c JOIN usages u ON u.sense=c.sense
    JOIN utterances t ON t.practice=u.practice AND t.line=u.line
    JOIN practices p ON p.id=u.practice JOIN situations s ON s.id=p.situation
    WHERE p.lang=?1
    GROUP BY c.sense,p.id
)
SELECT sense,description,seen_at,priority,learner_turn FROM contexts
-- A learner can keep reading without grading again. Rotate eligible senses
-- by their latest dialogue activity, keeping each sense's newest scenes first.
ORDER BY priority DESC,difficult DESC,max(seen_at) OVER (PARTITION BY sense),
    due,sense,seen_at DESC,id`

func HistoryForGeneration(ctx context.Context, db *sql.DB, lang string, now int64) (GenerationHistory, error) {
	var h GenerationHistory
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return h, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, interest, lang).Scan(&h.Interest)
	if err != nil && err != sql.ErrNoRows {
		return h, err
	}
	// Include empty shelves. A previously opened category remains a useful
	// browsing destination even when all its dialogues have been consumed.
	rows, err := tx.QueryContext(ctx, `SELECT s.category,sum(`+unopened+`)
		FROM practices p JOIN situations s ON p.situation=s.id
		WHERE p.lang=? AND length(s.category)<=100
		GROUP BY s.category ORDER BY count(*) DESC,max(p.created_at) DESC,s.category LIMIT 24`, lang)
	if err != nil {
		return h, err
	}
	defer rows.Close()
	h.UnreadByCategory = make(map[string]int)
	for rows.Next() {
		var name string
		var count int
		if err := rows.Scan(&name, &count); err != nil {
			return h, err
		}
		h.UnreadByCategory[name] = count
	}
	if err := rows.Err(); err != nil {
		return h, err
	}
	// Compare only recent material. Bound the input before ranking by category
	// so an old library cannot make review cost grow with the entire history.
	rows, err = tx.QueryContext(ctx, `WITH recent AS (
        SELECT situation,created_at,id FROM practices WHERE lang=? ORDER BY created_at DESC,id DESC LIMIT 100
    ) SELECT s.category,substr(s.description,1,120) FROM recent r
      JOIN situations s ON s.id=r.situation ORDER BY r.created_at DESC,r.id DESC`, lang)
	if err != nil {
		return h, err
	}
	defer rows.Close()
	h.RecentByCategory = make(map[string][]string)
	for rows.Next() {
		var label, description string
		if err := rows.Scan(&label, &description); err != nil {
			return h, err
		}
		h.RecentSituations = append(h.RecentSituations, description)
		if len(h.RecentByCategory[label]) < 4 {
			h.RecentByCategory[label] = append(h.RecentByCategory[label], description)
		}
	}
	if err := rows.Err(); err != nil {
		return h, err
	}
	rows, err = tx.QueryContext(ctx, "SELECT substr(title,1,100) FROM practices WHERE lang=? ORDER BY created_at DESC,id DESC LIMIT 12", lang)
	if err != nil {
		return h, err
	}
	defer rows.Close()
	for rows.Next() {
		var title string
		if err := rows.Scan(&title); err != nil {
			return h, err
		}
		h.RecentTitles = append(h.RecentTitles, title)
	}
	if err := rows.Err(); err != nil {
		return h, err
	}
	// Repeated expressions in unopened stock crowd out new material. Limit
	// context to the newest 50 practices regardless of the full history size.
	rows, err = tx.QueryContext(ctx, `WITH stock AS (
        SELECT p.id FROM practices p WHERE p.lang=? AND `+unopened+`
        ORDER BY p.created_at DESC,p.id LIMIT 50
    ) SELECT DISTINCT u.lemma,u.sense FROM stock JOIN usages u ON u.practice=stock.id ORDER BY u.lemma,u.sense`, lang)
	if err != nil {
		return h, err
	}
	defer rows.Close()
	h.StockSenses = make(map[string]bool)
	for rows.Next() {
		var lemma, sense string
		if err := rows.Scan(&lemma, &sense); err != nil {
			return h, err
		}
		h.StockSenses[sense] = true
		if len(h.StockLemmas) < 50 && len([]rune(lemma)) <= 64 && lemma != "" && (len(h.StockLemmas) == 0 || h.StockLemmas[len(h.StockLemmas)-1] != lemma) {
			h.StockLemmas = append(h.StockLemmas, lemma)
		}
	}
	if err := rows.Err(); err != nil {
		return h, err
	}
	rows, err = tx.QueryContext(ctx, reviewContexts, lang, now)
	if err != nil {
		return h, err
	}
	defer rows.Close()
	for rows.Next() {
		var sense, scene string
		var seen sql.NullInt64
		var priority, learner bool
		if err := rows.Scan(&sense, &scene, &seen, &priority, &learner); err != nil {
			return h, err
		}
		n := len(h.Reviews)
		if n == 0 || h.Reviews[n-1].Sense != sense {
			h.Reviews = append(h.Reviews, ReviewHistory{Sense: sense, Priority: priority})
		}
		candidate := &h.Reviews[len(h.Reviews)-1]
		if seen.Valid {
			candidate.Seen = append(candidate.Seen, scene)
		} else if learner {
			// Partner dialogue remains available for listening. Only a learner
			// turn satisfies demand for a speaking opportunity.
			candidate.Unread = append(candidate.Unread, scene)
		}
	}
	return h, rows.Err()
}
