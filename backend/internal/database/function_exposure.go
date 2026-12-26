package database

import (
	"context"
	"database/sql"
	"errors"
)

// FunctionPractice describes exposure to a function and grammar pair. Practices
// counts distinct published practices with qualifying learner activity. It does
// not imply that the learner has mastered the function or grammar.
type FunctionPractice struct {
	Function     string `json:"function"`
	GrammarFocus string `json:"grammarFocus"`
	Practices    int    `json:"practices"`
	LastExposure int64  `json:"lastExposure"`
}

// FunctionExposure returns the 16 most recently encountered function/grammar
// pairs from retained published scenes. Playback loops count once per practice.
func FunctionExposure(ctx context.Context, db *sql.DB, lang string) ([]FunctionPractice, error) {
	if !studyLanguage(lang) {
		return nil, errors.New("invalid function exposure language")
	}
	rows, err := db.QueryContext(ctx, `WITH scenes AS (
        SELECT CASE WHEN json_valid(payload) THEN json_extract(payload,'$.practiceId') END AS practice_id,
               CASE WHEN json_valid(payload) THEN json_extract(payload,'$.function') END AS function,
               CASE WHEN json_valid(payload) THEN json_extract(payload,'$.grammarFocus') END AS grammar
        FROM generation_history WHERE lang=? AND stage='published_scene'
    )
    SELECT s.function,s.grammar,count(DISTINCT p.id),max(e.occurred_at)
    FROM scenes s JOIN practices p ON p.id=s.practice_id AND p.lang=?
    JOIN events e ON e.practice=p.id AND e.lang=p.lang AND e.kind IN ('open','lookup','repeat')
    WHERE typeof(s.function)='text' AND typeof(s.grammar)='text'
      AND length(trim(s.function)) BETWEEN 1 AND 120 AND length(trim(s.grammar)) BETWEEN 1 AND 160
    GROUP BY s.function,s.grammar
    ORDER BY max(e.occurred_at) DESC,s.function,s.grammar LIMIT 16`, lang, lang)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]FunctionPractice, 0)
	for rows.Next() {
		var item FunctionPractice
		if err := rows.Scan(&item.Function, &item.GrammarFocus, &item.Practices, &item.LastExposure); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}
