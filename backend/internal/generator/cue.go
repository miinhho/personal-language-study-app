package generator

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	dictionary "github.com/miinhho/personal-language-study-app/backend/internal/lexicon"
)

type Sense = dictionary.Sense

type Lookup struct {
	Lang      string `json:"lang" jsonschema:"en or ja"`
	Lemma     string `json:"lemma,omitempty" jsonschema:"Dictionary form, common inflection, reading or exact sense ID"`
	Cue       string `json:"cue,omitempty" jsonschema:"Optional context lemma or sense ID in the same language for ranking lemma results"`
	RelatedTo string `json:"relatedTo,omitempty" jsonschema:"Sense ID instead of lemma to list related senses"`
	Offset    int    `json:"offset,omitempty" jsonschema:"Skip this many results. Use 50 for the second page."`
}

func Search(ctx context.Context, db *sql.DB, q Lookup) ([]Sense, error) {
	q.Lemma = database.LookupTerm(q.Lemma)
	q.Cue = database.LookupTerm(q.Cue)
	q.RelatedTo = strings.TrimSpace(q.RelatedTo)
	if (q.Lang != "en" && q.Lang != "ja") || (q.Lemma == "") == (q.RelatedTo == "") || q.Offset < 0 {
		return nil, errors.New("provide lang (en/ja), either lemma or relatedTo, and a nonnegative offset")
	}

	if q.RelatedTo != "" {
		if q.Cue != "" {
			return nil, errors.New("cue requires a lemma")
		}
		return database.RelatedSenses(ctx, db, q.Lang, q.RelatedTo, q.Offset)
	}
	if q.Cue != "" {
		cues, err := database.CueVectors(ctx, db, q.Lang, q.Cue)
		if err != nil {
			return nil, err
		}
		if len(cues) > 0 {
			matches, err := database.Candidates(ctx, db, q.Lang, q.Lemma)
			if err != nil {
				return nil, err
			}
			return dictionary.Rank(matches, cues, q.Offset)
		}
	}
	return database.LemmaSenses(ctx, db, q.Lang, q.Lemma, q.Offset)
}

type situationQuery struct {
	Lang  string `json:"lang" jsonschema:"en or ja"`
	Sense string `json:"sense,omitempty" jsonschema:"Exact sense ID to focus on. Omit to sample new topics."`
}

type suggestion struct {
	Target    Sense   `json:"target"`
	Neighbors []Sense `json:"neighbors"`
}

func suggestions(ctx context.Context, db *sql.DB, q situationQuery) ([]suggestion, error) {
	if q.Lang != "en" && q.Lang != "ja" {
		return nil, errors.New("expected en or ja")
	}
	targets, err := database.ContextTargets(ctx, db, q.Lang, q.Sense)
	if err != nil {
		return nil, err
	}
	out := make([]suggestion, 0, len(targets))
	for _, target := range targets {
		related, err := database.RelatedSenses(ctx, db, q.Lang, target.ID, 0)
		if err != nil {
			return nil, err
		}
		item := suggestion{Target: target, Neighbors: []Sense{}}
		seen := map[string]bool{target.Lemma: true}
		for _, s := range related {
			if seen[s.Lemma] {
				continue
			}
			seen[s.Lemma] = true
			item.Neighbors = append(item.Neighbors, s)
			if len(item.Neighbors) == 5 {
				break
			}
		}
		out = append(out, item)
	}
	return out, nil
}
