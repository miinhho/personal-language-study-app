package generator

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"
)

// Compare the plan with published goals across categories. E5 ranks candidates;
// the editor decides whether an actual exchange repeats an earlier one.
func similarGoals(ctx context.Context, scenes []sceneBrief, history []string) ([]string, error) {
	python := os.Getenv("STUDY_SCENE_PYTHON")
	if python == "" || len(scenes) == 0 || len(history) == 0 {
		return nil, nil
	}
	if !filepath.IsAbs(python) {
		return nil, fmt.Errorf("STUDY_SCENE_PYTHON must be an absolute path")
	}
	queries := make([]string, len(scenes))
	for i, s := range scenes {
		queries[i] = s.Goal
	}
	input, err := json.Marshal(map[string][]string{"queries": queries, "history": history})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, "-I", "-m", "study_pipeline.scene_similarity")
	cmd.Stdin = bytes.NewReader(input)
	data, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("compare scenes with local E5: %w", err)
	}
	var scores [][]float64
	if err := json.Unmarshal(data, &scores); err != nil {
		return nil, err
	}
	return nearestGoals(history, len(queries), scores)
}

func nearestGoals(history []string, count int, scores [][]float64) ([]string, error) {
	if len(scores) != count {
		return nil, fmt.Errorf("missing scene similarity rows")
	}
	var selected []string
	for _, row := range scores {
		if len(row) != len(history)+count {
			return nil, fmt.Errorf("invalid similarity row")
		}
		indices := make([]int, len(history))
		for i := range indices {
			indices[i] = i
		}
		slices.SortStableFunc(indices, func(i, j int) int {
			if row[i] > row[j] {
				return -1
			}
			if row[i] < row[j] {
				return 1
			}
			return 0
		})
		for _, i := range indices[:min(3, len(indices))] {
			if !slices.Contains(selected, history[i]) {
				selected = append(selected, history[i])
			}
		}
	}
	return selected, nil
}

func historyGoals(raw []string, recent map[string][]string) []string {
	var goals []string
	for _, data := range raw {
		var brief sceneBrief
		if json.Unmarshal([]byte(data), &brief) == nil && brief.Goal != "" {
			goals = append(goals, brief.Goal)
		}
	}
	for _, category := range categories {
		for _, s := range recent[category] {
			if s != "" && !slices.Contains(goals, s) {
				goals = append(goals, s)
			}
		}
	}
	return goals
}
