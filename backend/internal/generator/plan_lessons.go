package generator

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

// Assignment describes one lesson. Sense, when present, must be used by the
// learner in a new context. RelatedSenses are optional suggestions for general
// lessons, not required vocabulary.
type Assignment struct {
	Category           string                  `json:"category"`
	Sense              string                  `json:"sense,omitempty"`
	Lemma              string                  `json:"lemma,omitempty"`
	Gloss              string                  `json:"gloss,omitempty"`
	Priority           bool                    `json:"priority,omitempty"`
	PreviousSituations []string                `json:"previousSituations,omitempty"`
	RecentSituations   []string                `json:"recentSituations,omitempty"`
	CategorySituations []string                `json:"categorySituations,omitempty"`
	StockLemmas        []string                `json:"stockLemmas,omitempty"`
	Learner            database.LearnerProfile `json:"learner"`
	RelatedSenses      []PlanSense             `json:"relatedSenses,omitempty"`
}

type PlanSense struct {
	Sense string `json:"sense"`
	Lemma string `json:"lemma"`
	Gloss string `json:"gloss"`
}

// planLessons uses observed activity, available stock and dictionary evidence.
// Priority-only requests return fewer than n assignments when no uncovered
// priority reviews remain. General lessons have no mandatory lexical target.
func planLessons(ctx context.Context, db, lex *sql.DB, lang string, n int, priorityOnly bool) ([]Assignment, error) {
	return planLessonsMode(ctx, db, lex, lang, n, priorityOnly, false)
}

// generalLesson supplies a fresh general assignment when a targeted attempt
// cannot be completed. It never reselects a mandatory review target.
func generalLesson(ctx context.Context, db, lex *sql.DB, lang string) (Assignment, error) {
	lessons, err := planLessonsMode(ctx, db, lex, lang, 1, false, true)
	if err != nil {
		return Assignment{}, err
	}
	return lessons[0], nil
}

func planLessonsMode(ctx context.Context, db, lex *sql.DB, lang string, n int, priorityOnly, generalOnly bool) ([]Assignment, error) {
	if (lang != "en" && lang != "ja") || n < 1 {
		return nil, fmt.Errorf("invalid lesson language or count")
	}
	learner, err := database.LearnerForGeneration(ctx, db, lang)
	if err != nil {
		return nil, err
	}
	history, err := database.HistoryForGeneration(ctx, db, lang, time.Now().UnixMilli())
	if err != nil {
		return nil, err
	}
	labels := append([]string(nil), categories()...)
	if len(labels) == 0 {
		return nil, errors.New("no lesson categories")
	}
	stock := make(map[string]int, len(labels))
	for _, label := range labels {
		stock[label] = history.UnreadByCategory[label]
	}
	interest := history.Interest
	used := make(map[string]bool)
	result := make([]Assignment, 0, n)
	base := func(label string) Assignment {
		return Assignment{Category: label, Learner: learner,
			RecentSituations:   planScenes(history.RecentSituations, 12),
			CategorySituations: planScenes(history.RecentByCategory[label], 4),
			StockLemmas:        append([]string(nil), history.StockLemmas[:min(20, len(history.StockLemmas))]...)}
	}
	// History orders due reviews by priority and recency. An unread or newly
	// offered learner turn already covers a request until further activity.
	for _, review := range history.Reviews {
		if generalOnly {
			break
		}
		if len(result) >= n {
			break
		}
		if used[review.Sense] || (priorityOnly && !review.Priority) || !planReviewUncovered(review) {
			continue
		}
		hit, err := database.SenseContext(ctx, lex, lang, review.Sense)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		label := planCategory(labels, stock, interest)
		a := base(label)
		a.Sense, a.Lemma, a.Gloss, a.Priority = hit.Target.ID, hit.Target.Lemma, hit.Target.Gloss, review.Priority
		a.PreviousSituations = planScenes(review.Seen, 4)
		result = append(result, a)
		used[review.Sense] = true
		stock[label]++
	}
	if priorityOnly || len(result) == n {
		return result, nil
	}
	// Related senses are optional. Bound dictionary work to the most recent
	// observed anchors, preferring explicitly known ones from the profile.
	bounded := learner
	if len(bounded.Anchors) > 3 {
		bounded.Anchors = bounded.Anchors[:3]
	}
	neighbors, err := database.LearnerNeighbors(ctx, lex, lang, bounded)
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
		if neighbor.Relation == "antonym" || seen[neighbor.Sense] || used[neighbor.Sense] {
			continue
		}
		seen[neighbor.Sense] = true
		related = append(related, PlanSense{neighbor.Sense, neighbor.Lemma, neighbor.Gloss})
		if len(related) >= 6 {
			break
		}
	}
	for len(result) < n {
		label := planCategory(labels, stock, interest)
		a := base(label)
		if len(related) > 0 {
			a.RelatedSenses = append([]PlanSense(nil), related[:min(3, len(related))]...)
			related = append(related[1:], related[0])
		}
		result = append(result, a)
		stock[label]++
	}
	return result, nil
}

func planReviewUncovered(review database.ReviewHistory) bool {
	seen := make(map[string]bool)
	for _, scene := range review.Seen {
		seen[planSceneKey(scene)] = true
	}
	for _, scene := range append(append([]string(nil), review.Unread...), review.Offered...) {
		if !seen[planSceneKey(scene)] {
			return false
		}
	}
	return true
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

func planCategory(labels []string, stock map[string]int, interest string) string {
	best := labels[0]
	for _, label := range labels[1:] {
		if stock[label] < stock[best] || (stock[label] == stock[best] && label == interest) {
			best = label
		}
	}
	return best
}
