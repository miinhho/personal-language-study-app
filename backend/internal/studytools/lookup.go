package studytools

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/miinhho/personal-language-study-app/backend/internal/lexicon"
)

type Sense = lexicon.Sense

type Lookup struct {
	Lang      string `json:"lang" jsonschema:"en or ja"`
	Lemma     string `json:"lemma,omitempty" jsonschema:"Dictionary form, common inflection, reading or exact sense ID"`
	Cue       string `json:"cue,omitempty" jsonschema:"Optional context lemma or sense ID in the same language for ranking lemma results"`
	RelatedTo string `json:"relatedTo,omitempty" jsonschema:"Sense ID instead of lemma to list related senses"`
	Offset    int    `json:"offset,omitempty" jsonschema:"Skip this many results. Use 50 for the second page."`
}

func Search(ctx context.Context, db *sql.DB, q Lookup) ([]Sense, error) {
	q.Lemma = lexicon.LookupTerm(q.Lemma)
	q.Cue = lexicon.LookupTerm(q.Cue)
	q.RelatedTo = strings.TrimSpace(q.RelatedTo)
	if (q.Lang != "en" && q.Lang != "ja") || (q.Lemma == "") == (q.RelatedTo == "") || q.Offset < 0 {
		return nil, errors.New("provide lang (en/ja), either lemma or relatedTo, and a nonnegative offset")
	}

	if q.RelatedTo != "" {
		if q.Cue != "" {
			return nil, errors.New("cue requires a lemma")
		}
		return lexicon.RelatedSenses(ctx, db, q.Lang, q.RelatedTo, q.Offset)
	}
	if q.Cue != "" {
		cues, err := lexicon.CueVectors(ctx, db, q.Lang, q.Cue)
		if err != nil {
			return nil, err
		}
		if len(cues) > 0 {
			matches, err := lexicon.Candidates(ctx, db, q.Lang, q.Lemma)
			if err != nil {
				return nil, err
			}
			return lexicon.Rank(matches, cues, q.Offset)
		}
	}
	return lexicon.LemmaSenses(ctx, db, q.Lang, q.Lemma, q.Offset)
}

type SituationQuery struct {
	Lang  string `json:"lang" jsonschema:"en or ja"`
	Sense string `json:"sense" jsonschema:"Exact sense ID from lookup or the requested review target"`
}

func Suggestions(ctx context.Context, db *sql.DB, q SituationQuery) (lexicon.UsageContext, error) {
	if (q.Lang != "en" && q.Lang != "ja") || q.Sense == "" {
		return lexicon.UsageContext{}, errors.New("supply lang (en/ja) and a sense ID from lookup")
	}
	item, err := lexicon.SenseContext(ctx, db, q.Lang, q.Sense)
	if errors.Is(err, sql.ErrNoRows) {
		return item, errors.New("unknown sense for this language")
	}
	if err != nil {
		return item, err
	}
	related, err := lexicon.RelatedSenses(ctx, db, q.Lang, item.Target.ID, 0)
	if err != nil {
		return item, err
	}
	item.Neighbors = []Sense{}
	seen := map[string]bool{item.Target.Lemma: true}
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
	return item, nil
}
