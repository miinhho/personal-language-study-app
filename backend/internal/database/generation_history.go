package database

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
	maxStageBytes  = 256 * 1024
	stageRetention = 500
	sceneRetention = 100
)

// RecordStage stores a model output locally. Callers must pass only output data,
// never prompts, credentials, or transport metadata. Oversized output is marked
// as truncated and cannot contribute to verdict counts.
func RecordStage(ctx context.Context, db *sql.DB, lang, runID, stage, payload string) error {
	if stage == "published_scene" {
		return errors.New("published scenes must be recorded with the practice")
	}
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
	truncated := len(payload) > maxStageBytes
	if stage == "published_scene" && (truncated || !json.Valid([]byte(payload))) {
		return errors.New("published scene must be bounded JSON")
	}
	if truncated {
		payload = payload[:maxStageBytes]
		for !utf8.ValidString(payload) {
			payload = payload[:len(payload)-1]
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO generation_history(lang,run_id,stage,payload,truncated,created_at)
        VALUES(?,?,?,?,?,?)`, lang, runID, stage, payload, truncated, time.Now().UnixMilli()); err != nil {
		return err
	}
	// Keep scene history independently of verbose model outputs.
	if stage == "published_scene" {
		_, err := tx.ExecContext(ctx, `DELETE FROM generation_history WHERE lang=? AND stage='published_scene'
            AND id NOT IN (SELECT id FROM generation_history WHERE lang=? AND stage='published_scene' ORDER BY id DESC LIMIT ?)`, lang, lang, sceneRetention)
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM generation_history WHERE lang=? AND stage!='published_scene'
        AND id NOT IN (SELECT id FROM generation_history WHERE lang=? AND stage!='published_scene' ORDER BY id DESC LIMIT ?)`, lang, lang, stageRetention)
	return err
}

// StageStat summarizes retained outputs. Verdict counts include only explicit
// boolean accepted fields in a JSON object or the objects of a JSON array.
type StageStat struct {
	Stage     string `json:"stage"`
	Outputs   int    `json:"outputs"`
	ValidJSON int    `json:"validJson"`
	Accepted  int    `json:"accepted"`
	Rejected  int    `json:"rejected"`
	Truncated int    `json:"truncated"`
}

// StageStats reports actual retained outputs, including malformed responses.
func StageStats(ctx context.Context, db *sql.DB, lang string) ([]StageStat, error) {
	if !studyLanguage(lang) {
		return nil, errors.New("invalid generation history language")
	}
	rows, err := db.QueryContext(ctx, `SELECT stage,payload,truncated FROM generation_history WHERE lang=? ORDER BY stage,id`, lang)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	stats := make([]StageStat, 0)
	for rows.Next() {
		var stage, payload string
		var truncated bool
		if err := rows.Scan(&stage, &payload, &truncated); err != nil {
			return nil, err
		}
		if len(stats) == 0 || stats[len(stats)-1].Stage != stage {
			stats = append(stats, StageStat{Stage: stage})
		}
		s := &stats[len(stats)-1]
		s.Outputs++
		if truncated {
			s.Truncated++
			continue
		}
		var value any
		if json.Unmarshal([]byte(payload), &value) != nil {
			continue
		}
		s.ValidJSON++
		count := func(v any) {
			if obj, ok := v.(map[string]any); ok {
				if accepted, ok := obj["accepted"].(bool); ok {
					if accepted {
						s.Accepted++
					} else {
						s.Rejected++
					}
				}
			}
		}
		if items, ok := value.([]any); ok {
			for _, item := range items {
				count(item)
			}
		} else {
			count(value)
		}
	}
	return stats, rows.Err()
}

// RecentScenes returns the newest published scene JSON, most recent first.
func RecentScenes(ctx context.Context, db *sql.DB, lang string) ([]string, error) {
	if !studyLanguage(lang) {
		return nil, errors.New("invalid generation history language")
	}
	rows, err := db.QueryContext(ctx, `SELECT payload FROM generation_history WHERE lang=? AND stage='published_scene' ORDER BY id DESC LIMIT ?`, lang, sceneRetention)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	scenes := make([]string, 0)
	for rows.Next() {
		var scene string
		if err := rows.Scan(&scene); err != nil {
			return nil, err
		}
		scenes = append(scenes, scene)
	}
	return scenes, rows.Err()
}
