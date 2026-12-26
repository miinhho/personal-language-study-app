package database

import (
	"context"
	"database/sql"
	"strings"
)

// LearnerProfile describes observed activity. A rating of Good or Easy is
// evidence of self-reported recall, not a proficiency level.
type LearnerProfile struct {
	ExposedSenses   int               `json:"exposedSenses"`
	RatedSenses     int               `json:"ratedSenses"`
	KnownSenses     int               `json:"knownSenses"`
	DifficultSenses int               `json:"difficultSenses"`
	UnratedSenses   int               `json:"unratedSenses"`
	KnownRatio      float64           `json:"knownRatio"`
	UnratedRatio    float64           `json:"unratedRatio"`
	Categories      []LearnerCategory `json:"categories,omitempty"`
	// Seen, Reserved and Anchors are planning inputs and are never sent to the model.
	Seen     map[string]bool `json:"-"`
	Reserved map[string]bool `json:"-"`
	Anchors  []LearnerSense  `json:"-"`
}

type LearnerCategory struct {
	Category string `json:"category"`
	Opened   int    `json:"opened"`
}

type LearnerSense struct {
	Sense    string
	Lemma    string
	Rating   int
	LastSeen int64
}

// LearnerForGeneration counts distinct senses from actual line activity and
// explicit lookups/collections. Merely generating or delivering a dialogue
// does not expose its vocabulary. Repeated playback does not inflate counts.
func LearnerForGeneration(ctx context.Context, db *sql.DB, lang string) (LearnerProfile, error) {
	p := LearnerProfile{Seen: make(map[string]bool), Reserved: make(map[string]bool)}
	rows, err := db.QueryContext(ctx, `WITH collected AS (
	    SELECT word,json_extract(payload,'$.source.usage.sense') sense
	    FROM events WHERE lang=?1 AND kind='collect'
	), grades AS (
	    SELECT word,json_extract(payload,'$.rating') rating,
	      row_number() OVER (PARTITION BY word,json_extract(payload,'$.direction') ORDER BY occurred_at DESC,id DESC) rn
	    FROM events WHERE lang=?1 AND kind='grade'
	), activity AS (
	    SELECT u.sense,u.lemma,e.occurred_at at
	    FROM events e JOIN usages u ON u.practice=e.practice
	      AND u.line=json_extract(e.payload,'$.progress.line')
	    WHERE e.lang=?1 AND e.kind IN ('open','position','play','repeat')
	    UNION ALL
	    SELECT json_extract(payload,'$.source.usage.sense'),
	      json_extract(payload,'$.source.usage.lemma'),occurred_at
	    FROM events WHERE lang=?1 AND kind IN ('lookup','collect')
	), exposure AS (
	    SELECT sense,coalesce(max(lemma),'') lemma,coalesce(max(at),0) last_seen FROM activity
	    WHERE sense IS NOT NULL AND sense<>'' AND sense NOT LIKE 'chunk:%' GROUP BY sense
	), rated AS (
	    SELECT c.sense,g.rating,
	      row_number() OVER (PARTITION BY c.sense ORDER BY
	        CASE WHEN g.rating<=2 THEN 0 ELSE 1 END,g.rating) rn
	    FROM collected c JOIN grades g ON g.word=c.word AND g.rn=1
	    WHERE c.sense IS NOT NULL AND c.sense<>''
	)
	SELECT e.sense,e.lemma,e.last_seen,coalesce(r.rating,0)
	FROM exposure e LEFT JOIN rated r ON r.sense=e.sense AND r.rn=1
	ORDER BY CASE WHEN r.rating>=3 THEN 0 WHEN r.rating=0 OR r.rating IS NULL THEN 1 ELSE 2 END,
	  e.last_seen DESC,e.sense`, lang)
	if err != nil {
		return p, err
	}
	var anchors [3][]LearnerSense
	for rows.Next() {
		var s LearnerSense
		if err := rows.Scan(&s.Sense, &s.Lemma, &s.LastSeen, &s.Rating); err != nil {
			rows.Close()
			return p, err
		}
		p.Seen[s.Sense] = true
		p.ExposedSenses++
		switch {
		case s.Rating >= 3:
			p.KnownSenses++
		case s.Rating > 0:
			p.DifficultSenses++
		default:
			p.UnratedSenses++
		}
		// Manual selections cannot anchor a dictionary relation.
		if !strings.HasPrefix(s.Sense, "manual:") {
			group := 1
			if s.Rating >= 3 {
				group = 0
			} else if s.Rating > 0 {
				group = 2
			}
			if len(anchors[group]) < 8 {
				anchors[group] = append(anchors[group], s)
			}
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return p, err
	}
	if err := rows.Close(); err != nil {
		return p, err
	}
	for i := 0; i < 8; i++ {
		for _, group := range anchors {
			if i < len(group) {
				p.Anchors = append(p.Anchors, group[i])
			}
		}
	}
	p.RatedSenses = p.KnownSenses + p.DifficultSenses
	// Only explicit recall ratings provide evidence for difficulty guidance.
	// Exposure and annotation coverage can change independently of recall.
	if p.RatedSenses > 0 {
		p.KnownRatio = float64(p.KnownSenses) / float64(p.RatedSenses)
	}
	if p.ExposedSenses > 0 {
		p.UnratedRatio = float64(p.UnratedSenses) / float64(p.ExposedSenses)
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
