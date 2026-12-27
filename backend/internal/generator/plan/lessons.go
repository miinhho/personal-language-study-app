package plan

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"

	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
)

// Assignment describes a natural experience. RelatedSenses are optional
// dictionary suggestions, never required words or review targets.
type Assignment struct {
	Interaction        string                 `json:"interaction,omitempty"`
	Category           string                 `json:"category"`
	RecentSituations   []string               `json:"recentSituations,omitempty"`
	CategorySituations []string               `json:"categorySituations,omitempty"`
	RecentOpenings     []learner.OpeningTurn  `json:"recentOpenings,omitempty"`
	StockLemmas        []string               `json:"stockLemmas,omitempty"`
	Learner            learner.LearnerProfile `json:"learner"`
	RelatedSenses      []PlanSense            `json:"relatedSenses,omitempty"`
}

type PlanSense struct {
	Sense string `json:"sense"`
	Lemma string `json:"lemma"`
	Gloss string `json:"gloss"`
}

// Lessons balances available experiences and rotates away from recent
// situations. Interest breaks ties. Exposure is context, never a mastery claim.
func Lessons(ctx context.Context, db, lex *sql.DB, lang string, n int) ([]Assignment, error) {
	if (lang != "en" && lang != "ja") || n < 1 || n > 10 {
		return nil, errors.New("invalid lesson language or count")
	}
	profile, err := learner.LearnerForGeneration(ctx, db, lang)
	if err != nil {
		return nil, err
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
	stock := make(map[string]int, len(labels))
	last := make(map[string]int, len(labels))
	ages := make(map[string]int, len(history.RecentSituations))
	for i, scene := range history.RecentSituations {
		ages[planSceneKey(scene)] = i
	}
	for _, label := range labels {
		stock[label] = history.UnreadByCategory[label]
		last[label] = -1
		for _, scene := range history.RecentByCategory[label] {
			if age, ok := ages[planSceneKey(scene)]; ok {
				last[label] = age
				break
			}
		}
	}
	// Dictionary neighbors are optional and bounded to a few observed anchors.
	bounded := profile
	if len(bounded.Anchors) > 3 {
		bounded.Anchors = bounded.Anchors[:3]
	}
	neighbors, err := learner.LearnerNeighbors(ctx, lex, lang, bounded)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(neighbors, func(i, j int) bool {
		if neighbors[i].Score != neighbors[j].Score {
			return neighbors[i].Score > neighbors[j].Score
		}
		return neighbors[i].Sense < neighbors[j].Sense
	})
	var related []PlanSense
	seen := make(map[string]bool)
	for _, neighbor := range neighbors {
		if neighbor.Relation == "antonym" || seen[neighbor.Sense] {
			continue
		}
		seen[neighbor.Sense] = true
		related = append(related, PlanSense{neighbor.Sense, neighbor.Lemma, neighbor.Gloss})
		if len(related) == 6 {
			break
		}
	}
	result := make([]Assignment, 0, n)
	for len(result) < n {
		best := labels[0]
		for _, label := range labels[1:] {
			older := last[best] >= 0 && (last[label] < 0 || last[label] > last[best])
			if stock[label] < stock[best] ||
				(stock[label] == stock[best] && older) ||
				(stock[label] == stock[best] && last[label] == last[best] && label == history.Interest) {
				best = label
			}
		}
		a := Assignment{Category: best, Learner: profile, Interaction: interaction(lang, history.Published+len(result)),
			RecentSituations:   planScenes(history.RecentSituations, 12),
			CategorySituations: planScenes(history.RecentByCategory[best], 4),
			RecentOpenings:     history.RecentOpenings,
			StockLemmas:        append([]string(nil), history.StockLemmas[:min(20, len(history.StockLemmas))]...)}
		if len(related) > 0 {
			a.RelatedSenses = append([]PlanSense(nil), related[:min(3, len(related))]...)
			related = append(related[1:], related[0])
		}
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
