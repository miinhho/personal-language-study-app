package publication

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxStageBytes  = 256 * 1024
	stageRetention = 500
	sceneRetention = 100
)

// RecordStage stores a model output locally. Callers must pass only output data,
// never prompts, credentials, or transport metadata. Oversized output is marked
// as truncated and cannot contribute to verdict counts.
func RecordStage(ctx context.Context, db *sql.DB, lang, runID, stage, payload string) error {
	if stage != "producer" && stage != "reviewer" {
		return errors.New("expected a producer or reviewer output")
	}
	return appendStage(ctx, db, lang, runID, stage, payload)
}

func appendStage(ctx context.Context, db *sql.DB, lang, runID, stage, payload string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := recordStage(ctx, tx, lang, runID, stage, payload); err != nil {
		return err
	}
	return tx.Commit()
}

func recordStage(ctx context.Context, tx *sql.Tx, lang, runID, stage, payload string) error {
	if !studyLanguage(lang) || len(runID) == 0 || len(runID) > 128 || len(stage) == 0 || len(stage) > 40 {
		return errors.New("invalid generation history language, run or stage")
	}
	for _, c := range stage {
		if (c < 'a' || c > 'z') && c != '_' {
			return errors.New("invalid generation history stage")
		}
	}
	payload = strings.ToValidUTF8(payload, "\uFFFD")
	truncated := len(payload) > MaxStageBytes
	if stage == "published_scene" && (truncated || !json.Valid([]byte(payload))) {
		return errors.New("published scene must be bounded JSON")
	}
	if truncated {
		payload = payload[:MaxStageBytes]
		for !utf8.ValidString(payload) {
			payload = payload[:len(payload)-1]
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO generation_history(lang,run_id,stage,payload,truncated,created_at)
        VALUES(?,?,?,?,?,?)`, lang, runID, stage, payload, truncated, time.Now().UnixMilli()); err != nil {
		return err
	}
	// Keep timing samples and published scenes from displacing model outputs.
	if stage == "published_scene" || stage == "acp_response" {
		limit := stageRetention
		if stage == "published_scene" {
			limit = sceneRetention
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM generation_history WHERE lang=?1 AND stage=?2
            AND id NOT IN (SELECT id FROM generation_history WHERE lang=?1 AND stage=?2 ORDER BY id DESC LIMIT ?3)`, lang, stage, limit)
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM generation_history WHERE lang=? AND stage NOT IN ('published_scene','acp_response')
        AND id NOT IN (SELECT id FROM generation_history WHERE lang=? AND stage NOT IN ('published_scene','acp_response') ORDER BY id DESC LIMIT ?)`, lang, lang, stageRetention)
	return err
}

// StageStat counts retained outputs. A valid JSON envelope can describe an
// invalid model response. Only explicit review decisions count as verdicts.
type StageStat struct {
	Response           *ResponseStats `json:"response,omitempty"`
	Stage              string         `json:"stage"`
	Outputs            int            `json:"outputs"`
	ValidJSON          int            `json:"validJson"`
	Accepted           int            `json:"accepted"`
	Rejected           int            `json:"rejected"`
	Corrected          int            `json:"corrected"`
	InvalidResponses   int            `json:"invalidResponses"`
	Truncated          int            `json:"truncated"`
	PublishedPractices int            `json:"publishedPractices,omitempty"`
}

func StageStats(ctx context.Context, db *sql.DB, lang string) ([]StageStat, error) {
	if !studyLanguage(lang) {
		return nil, errors.New("invalid language")
	}
	rows, err := db.QueryContext(ctx, `WITH outputs AS (
        SELECT stage,truncated,
          CASE WHEN NOT truncated AND json_valid(payload) THEN payload END AS data
        FROM generation_history WHERE lang=?1 AND stage!='acp_response'
    ), reports AS (
        SELECT stage,truncated,data,
          CASE WHEN stage='reviewer' THEN
            CASE WHEN json_type(data,'$.invalidResponse') IS NOT NULL THEN 'invalid'
                 ELSE json_extract(data,'$.decision') END
          END AS decision,
          CASE WHEN stage='published_scene' THEN json_extract(data,'$.practiceId') END AS practice
        FROM outputs
    )
    SELECT stage,count(*),count(data),sum(truncated),
        count(*) FILTER (WHERE decision='approve'),
        count(*) FILTER (WHERE decision='reject'),
        count(*) FILTER (WHERE decision='correct'),
        count(*) FILTER (WHERE decision='invalid'),
        count(DISTINCT p.id)
    FROM reports r LEFT JOIN practices p ON p.id=r.practice AND p.lang=?1
    GROUP BY stage ORDER BY stage`, lang)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	stats := []StageStat{}
	for rows.Next() {
		var s StageStat
		if err := rows.Scan(&s.Stage, &s.Outputs, &s.ValidJSON, &s.Truncated, &s.Accepted, &s.Rejected, &s.Corrected, &s.InvalidResponses, &s.PublishedPractices); err != nil {
			return nil, err
		}
		stats = append(stats, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return withResponses(ctx, db, lang, stats)
}
