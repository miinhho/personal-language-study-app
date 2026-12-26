package database

import (
	"context"
	"database/sql"
	"strings"
)

// LearnerProfile describes exposure to vocabulary and scenes.
type LearnerProfile struct {
	ExposedSenses int               `json:"exposedSenses"`
	Categories    []LearnerCategory `json:"categories,omitempty"`
	Seen          map[string]bool   `json:"-"`
	Reserved      map[string]bool   `json:"-"`
	Anchors       []LearnerSense    `json:"-"`
}

type LearnerCategory struct {
	Category string `json:"category"`
	Opened   int    `json:"opened"`
}

type LearnerSense struct {
	Sense    string
	Lemma    string
	LastSeen int64
}

// LearnerForGeneration counts distinct senses from actual line activity and
// explicit lookups/collections. Merely generating or delivering a dialogue
// does not expose its vocabulary. Repeated playback does not inflate counts.
func LearnerForGeneration(ctx context.Context, db *sql.DB, lang string) (LearnerProfile, error) {
	p := LearnerProfile{Seen: make(map[string]bool), Reserved: make(map[string]bool)}
	rows, err := db.QueryContext(ctx, `WITH activity AS (
        SELECT u.sense,u.lemma,e.occurred_at at
        FROM events e JOIN usages u ON u.practice=e.practice
          AND u.line=json_extract(e.payload,'$.progress.line')
        WHERE e.lang=?1 AND e.kind IN ('open','position','play','repeat')
        UNION ALL
        SELECT json_extract(payload,'$.source.usage.sense'),
          json_extract(payload,'$.source.usage.lemma'),occurred_at
        FROM events WHERE lang=?1 AND kind IN ('lookup','collect')
    )
    SELECT sense,coalesce(max(lemma),''),coalesce(max(at),0) FROM activity
    WHERE sense IS NOT NULL AND sense<>'' AND sense NOT LIKE 'chunk:%'
    GROUP BY sense ORDER BY max(at) DESC,sense`, lang)
	if err != nil {
		return p, err
	}
	for rows.Next() {
		var s LearnerSense
		if err := rows.Scan(&s.Sense, &s.Lemma, &s.LastSeen); err != nil {
			rows.Close()
			return p, err
		}
		p.Seen[s.Sense] = true
		p.ExposedSenses++
		if !strings.HasPrefix(s.Sense, "manual:") && len(p.Anchors) < 8 {
			p.Anchors = append(p.Anchors, s)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return p, err
	}
	if err := rows.Close(); err != nil {
		return p, err
	}
	rows, err = db.QueryContext(ctx, `SELECT s.category,count(DISTINCT p.id)
	    FROM events e JOIN practices p ON p.id=e.practice AND p.lang=e.lang
	    JOIN situations s ON s.id=p.situation
	    WHERE e.lang=? AND e.kind='open' AND length(s.category)<=100
	    GROUP BY s.category ORDER BY count(DISTINCT p.id) DESC,s.category LIMIT 24`, lang)
	if err != nil {
		return p, err
	}
	for rows.Next() {
		var c LearnerCategory
		if err := rows.Scan(&c.Category, &c.Opened); err != nil {
			return p, err
		}
		p.Categories = append(p.Categories, c)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return p, err
	}
	if err := rows.Close(); err != nil {
		return p, err
	}
	// Unopened material is not evidence of exposure, but it already reserves
	// these senses for upcoming lessons.
	rows, err = db.QueryContext(ctx, `SELECT DISTINCT u.sense FROM usages u
	    JOIN practices p ON p.id=u.practice
	    LEFT JOIN practice_tasks task ON task.practice=u.practice
	    WHERE p.lang=? AND `+focusUsagePredicate+` AND `+unopened, lang)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		var sense string
		if err := rows.Scan(&sense); err != nil {
			return p, err
		}
		p.Reserved[sense] = true
	}
	return p, rows.Err()
}
