package database

import (
	"context"
	"database/sql"
	"errors"
)

// focusUsagePredicate expects usages u and a LEFT JOIN of practice_tasks task.
// Older tasks without a focus list retain the original all-usage behavior.
const focusUsagePredicate = `(coalesce(json_type(task.payload,'$.focusSenses'),'')!='array'
    OR EXISTS(SELECT 1 FROM json_each(task.payload,'$.focusSenses') f WHERE f.value=u.sense))`

// TasksForSense returns up to three published tasks whose dialogue uses the
// sense. The latest collection source comes first, followed by opened contexts
// and then unread tasks. Multiple occurrences in one practice contribute once.
func TasksForSense(ctx context.Context, db *sql.DB, lang, sense string) ([]string, error) {
	if !studyLanguage(lang) || sense == "" {
		return nil, errors.New("invalid task language or sense")
	}
	rows, err := db.QueryContext(ctx, `WITH candidates AS (
        SELECT p.id,p.created_at,t.payload FROM practice_tasks t JOIN practices p ON p.id=t.practice
        WHERE p.lang=?1 AND EXISTS(SELECT 1 FROM usages u WHERE u.practice=p.id AND u.sense=?2)
    ), latest_collect AS (
        SELECT e.practice FROM events e JOIN candidates c ON c.id=e.practice
        WHERE e.lang=?1 AND e.kind='collect' AND json_extract(e.payload,'$.source.usage.sense')=?2
        ORDER BY e.occurred_at DESC,e.id DESC LIMIT 1
    ), viewed AS (
        SELECT e.practice,max(e.occurred_at) last_at FROM events e JOIN candidates c ON c.id=e.practice
        WHERE e.lang=?1 AND (e.kind IN ('lookup','collect') OR (`+openedAt+`) IS NOT NULL)
        GROUP BY e.practice
    )
    SELECT c.payload FROM candidates c LEFT JOIN viewed v ON v.practice=c.id
    ORDER BY CASE WHEN c.id=(SELECT practice FROM latest_collect) THEN 0
                  WHEN v.last_at IS NOT NULL THEN 1 ELSE 2 END,
             v.last_at DESC,c.created_at DESC,c.id DESC LIMIT 3`, lang, sense)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]string, 0)
	for rows.Next() {
		var payload string
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		result = append(result, payload)
	}
	return result, rows.Err()
}

// TaskCoverage lists performed acts for unread practices and the 24 most
// recently encountered distinct practices. Repeated activity never adds a
// second entry for the same practice. Missing legacy task data is skipped.
func TaskCoverage(ctx context.Context, db *sql.DB, lang string) ([]string, error) {
	if !studyLanguage(lang) {
		return nil, errors.New("invalid task coverage language")
	}
	rows, err := db.QueryContext(ctx, `WITH encountered AS (
        SELECT e.practice,max(e.occurred_at) last_at FROM events e
        JOIN practices p ON p.id=e.practice AND p.lang=e.lang
        WHERE e.lang=?1 AND (e.kind IN ('lookup','collect') OR (`+openedAt+`) IS NOT NULL)
        GROUP BY e.practice
    ), recent AS (
        SELECT practice FROM encountered ORDER BY last_at DESC,practice DESC LIMIT 24
    ), selected AS (
        SELECT p.id FROM practices p WHERE p.lang=?1 AND `+unopened+`
        UNION SELECT practice FROM recent
    )
    SELECT json_extract(t.payload,'$.performed.act') FROM selected s
    JOIN practices p ON p.id=s.id JOIN practice_tasks t ON t.practice=p.id
    LEFT JOIN encountered e ON e.practice=p.id
    WHERE json_type(t.payload,'$.performed.act')='text' AND trim(json_extract(t.payload,'$.performed.act'))<>''
    ORDER BY coalesce(e.last_at,p.created_at) DESC,p.created_at DESC,p.id DESC`, lang)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]string, 0)
	for rows.Next() {
		var act string
		if err := rows.Scan(&act); err != nil {
			return nil, err
		}
		result = append(result, act)
	}
	return result, rows.Err()
}
