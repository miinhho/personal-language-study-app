package learner

import (
	"context"
	"database/sql"
	"encoding/json"
)

// New device streams are ordered by first arrival on this PC. A device which
// restored the previous one may have a slower clock. Inside a stream, only the
// sender's commit sequence matters. Older apps only supplied an event time.
const EventHistory = `
WITH history AS (
  SELECT id, occurred_at, json_extract(payload,'$.stream') AS stream,
         json_extract(payload,'$.sequence') AS seq,
         CASE WHEN json_extract(payload,'$.stream') IS NULL THEN 0 ELSE
           min(rowid) OVER (PARTITION BY json_extract(payload,'$.stream')) END AS epoch
    FROM events
)
`

type GenerationHistory struct {
	Published        int
	Interest         string
	RecentSituations []string
	RecentByCategory map[string][]string
	LatestRank       map[string]int // Newest publication is 1. Zero means outside the recent window.
	UnreadByCategory map[string]int
	RecentOpenings   []OpeningTurn
}

// OpeningTurn gives the writer concrete recent examples of who began a
// conversation. Mine identifies the learner's voice.
type OpeningTurn struct {
	Mine         bool     `json:"mine"`
	Text         string   `json:"text"`
	Category     string   `json:"category"`
	LearnerReply string   `json:"learnerReply,omitempty"`
	LearnerTurns []string `json:"learnerTurns,omitempty"`
}

// Count each recently selected dialogue once, regardless of playback loops.
const interest = `WITH activity AS (
    SELECT practice,occurred_at FROM events
    WHERE lang=?1 AND practice IN (SELECT id FROM practices WHERE lang=?1) AND kind IN ('open','collect','repeat','play','lookup')
    UNION ALL
    SELECT a.practice,a.last_at FROM practice_activity a
    JOIN practices p ON p.id=a.practice WHERE p.lang=?1
), recent AS (
    SELECT practice,max(occurred_at) last FROM activity
    GROUP BY practice ORDER BY last DESC,practice LIMIT 24
)
SELECT substr(s.category,1,100) FROM recent r JOIN practices p ON p.id=r.practice
JOIN situations s ON s.id=p.situation WHERE p.lang=?1
GROUP BY s.category ORDER BY count(*) DESC,max(r.last) DESC,s.category LIMIT 1`

// ExposureHistory returns recent scenes and unread stock for lesson planning.
// Review grades and schedules do not affect lesson selection.
func ExposureHistory(ctx context.Context, db *sql.DB, lang string) (GenerationHistory, error) {
	var h GenerationHistory
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return h, err
	}
	defer tx.Rollback()
	// Keep the publication count independent of the bounded prompt history.
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM practices WHERE lang=?", lang).Scan(&h.Published); err != nil {
		return h, err
	}
	err = tx.QueryRowContext(ctx, interest, lang).Scan(&h.Interest)
	if err != nil && err != sql.ErrNoRows {
		return h, err
	}
	// Custom imports must not push official categories out of the counts.
	rows, err := tx.QueryContext(ctx, `SELECT s.category,count(*)
        FROM practices p JOIN situations s ON p.situation=s.id
        WHERE p.lang=? AND `+unopened+` GROUP BY s.category`, lang)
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
	h.RecentByCategory = make(map[string][]string)
	h.LatestRank = make(map[string]int)
	h.RecentSituations, err = recentScenes(ctx, tx, lang, &h)
	if err != nil {
		return h, err
	}
	// Include newly published dialogues even before they are opened. This also
	// supplies the writer with same-day openings when a later slot is started.
	rows, err = tx.QueryContext(ctx, `WITH recent AS (
        SELECT id,situation,created_at FROM practices WHERE lang=? ORDER BY created_at DESC,id DESC LIMIT 12
    ) SELECT u.mine,substr(u.original,1,250),s.category,
        (SELECT json_group_array(turn) FROM (
          SELECT substr(reply.original,1,250) AS turn FROM utterances reply
          WHERE reply.practice=r.id AND reply.mine ORDER BY reply.line LIMIT 4
        ))
      FROM recent r
      JOIN utterances u ON u.practice=r.id AND u.line=0 JOIN situations s ON s.id=r.situation
      ORDER BY r.created_at DESC,r.id DESC`, lang)
	if err != nil {
		return h, err
	}
	defer rows.Close()
	for rows.Next() {
		var opening OpeningTurn
		var turns []byte
		if err := rows.Scan(&opening.Mine, &opening.Text, &opening.Category, &turns); err != nil {
			return h, err
		}
		if err := json.Unmarshal(turns, &opening.LearnerTurns); err != nil {
			return h, err
		}
		if !opening.Mine && len(opening.LearnerTurns) > 0 {
			opening.LearnerReply = opening.LearnerTurns[0]
		}
		h.RecentOpenings = append(h.RecentOpenings, opening)
	}
	return h, rows.Err()
}

// RecentSituations supplies only the scene context needed by a reviewer.
func RecentSituations(ctx context.Context, db *sql.DB, lang string) ([]string, error) {
	return recentScenes(ctx, db, lang, nil)
}

func recentScenes(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, lang string, history *GenerationHistory) ([]string, error) {
	var scenes []string
	// Compare only recent material. Bound the input before ranking by category
	// so an old library cannot make review cost grow with the entire history.
	rows, err := q.QueryContext(ctx, `WITH recent AS (
        SELECT situation,created_at,id FROM practices WHERE lang=? ORDER BY created_at DESC,id DESC LIMIT 100
    ) SELECT s.category,substr(s.description,1,120) FROM recent r
      JOIN situations s ON s.id=r.situation ORDER BY r.created_at DESC,r.id DESC`, lang)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var label, description string
		if err := rows.Scan(&label, &description); err != nil {
			return nil, err
		}
		scenes = append(scenes, description)
		if history != nil {
			if history.LatestRank[label] == 0 {
				history.LatestRank[label] = len(scenes)
			}
			if len(history.RecentByCategory[label]) < 4 {
				history.RecentByCategory[label] = append(history.RecentByCategory[label], description)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return scenes, nil
}
