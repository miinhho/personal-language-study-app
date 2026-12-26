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

// TasksForSense returns up to three recent published tasks whose dialogue uses
// the sense. Multiple occurrences in one practice contribute one task.
func TasksForSense(ctx context.Context, db *sql.DB, lang, sense string) ([]string, error) {
	if !studyLanguage(lang) || sense == "" {
		return nil, errors.New("invalid task language or sense")
	}
	rows, err := db.QueryContext(ctx, `SELECT t.payload FROM practice_tasks t
        JOIN practices p ON p.id=t.practice
        WHERE p.lang=? AND EXISTS(SELECT 1 FROM usages u WHERE u.practice=p.id AND u.sense=?)
        ORDER BY p.created_at DESC,p.id DESC LIMIT 3`, lang, sense)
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
