package plan

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
)

// Assignment describes the scene and prior conversations available to the writer.
type Assignment struct {
	Interaction        string                `json:"interaction,omitempty"`
	Category           string                `json:"category"`
	RecentSituations   []string              `json:"recentSituations,omitempty"`
	CategorySituations []string              `json:"categorySituations,omitempty"`
	RecentOpenings     []learner.OpeningTurn `json:"recentOpenings,omitempty"`
}

// Lessons balances available experiences and rotates away from recent
// situations. Interest breaks ties.
func Lessons(ctx context.Context, db *sql.DB, lang string, n int) ([]Assignment, error) {
	if (lang != "en" && lang != "ja") || n < 1 || n > 10 {
		return nil, errors.New("invalid lesson language or count")
	}
	history, err := learner.ExposureHistory(ctx, db, lang)
	if err != nil {
		return nil, err
	}
	labels := lesson.Categories()
	if len(labels) == 0 {
		return nil, errors.New("no lesson categories")
	}
	// Move only the last tie-breaker. Equal shelves in a bilingual library
	// should not produce the same daily menu on both sides.
	if lang == "ja" {
		half := len(labels) / 2
		labels = append(labels[half:], labels[:half]...)
	}
	stock := history.UnreadByCategory
	last := history.LatestRank
	result := make([]Assignment, 0, n)
	for len(result) < n {
		best := labels[0]
		for _, label := range labels[1:] {
			older := last[best] != 0 && (last[label] == 0 || last[label] > last[best])
			if stock[label] < stock[best] ||
				(stock[label] == stock[best] && older) ||
				(stock[label] == stock[best] && last[label] == last[best] && label == history.Interest) {
				best = label
			}
		}
		// Freeze only the daily choices. Each manuscript captures recent
		// situations and openings when its slot starts.
		a := Assignment{Category: best, Interaction: interaction(lang, history.Published+len(result)),
			CategorySituations: planScenes(history.RecentByCategory[best], 4)}
		result = append(result, a)
		stock[best]++
	}
	return result, nil
}

func planSceneKey(scene string) string {
	return strings.ToLower(strings.Join(strings.Fields(scene), " "))
}

func planScenes(scenes []string, limit int) []string {
	var result []string
	seen := make(map[string]bool)
	for _, scene := range scenes {
		key := planSceneKey(scene)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, scene)
		if len(result) == limit {
			break
		}
	}
	return result
}
