package generator

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

type curriculum struct {
	Learner    database.LearnerProfile `json:"learner"`
	Guidance   string                  `json:"guidance"`
	Candidates []curriculumSense       `json:"candidates,omitempty"`
	Contrasts  []curriculumSense       `json:"contrasts,omitempty"`
}

type curriculumSense struct {
	Sense        string  `json:"sense"`
	Lemma        string  `json:"lemma"`
	Gloss        string  `json:"gloss"`
	PartOfSpeech string  `json:"partOfSpeech,omitempty"`
	RegisterNote string  `json:"registerNote,omitempty"`
	Anchor       string  `json:"anchor,omitempty"`
	Relation     string  `json:"relation"`
	Score        float64 `json:"score,omitempty"`
}

// senseSupport contains evidence attached to one dictionary sense. Only
// explicit synonym edges are included, never broader or merely related words.
type senseSupport struct {
	Example  string   `json:"synsetExample,omitempty"`
	Synonyms []string `json:"synonyms,omitempty"`
}

func dictionarySupport(ctx context.Context, lex *sql.DB, lang string, sense string) (senseSupport, error) {
	hit, err := database.SenseContext(ctx, lex, lang, sense)
	if err != nil {
		return senseSupport{}, err
	}
	return supportForSense(ctx, lex, lang, hit.Target.ID, hit.SynsetExample)
}

func supportForSense(ctx context.Context, lex *sql.DB, lang, sense, example string) (senseSupport, error) {
	var support senseSupport
	if utf8.RuneCountInString(example) <= 320 {
		support.Example = example
	}
	var err error
	support.Synonyms, err = database.SenseSynonyms(ctx, lex, lang, sense)
	return support, err
}

// Fetch extra evidence only for the chosen writing tasks, keeping the planner's
// candidate list and its size unchanged.
func writerSupport(ctx context.Context, lex *sql.DB, lang string, scenes []sceneBrief) (map[string]senseSupport, error) {
	result := make(map[string]senseSupport)
	for _, scene := range scenes {
		if scene.Sense == "" {
			continue
		}
		if _, ok := result[scene.Sense]; ok {
			continue
		}
		support, err := dictionarySupport(ctx, lex, lang, scene.Sense)
		if err != nil {
			return nil, err
		}
		result[scene.Sense] = support
	}
	return result, nil
}

// lessonEvidence supplies dictionary evidence for a selected sense.
func lessonEvidence(ctx context.Context, lex *sql.DB, lang, sense string) (curriculumSense, error) {
	hit, err := database.SenseContext(ctx, lex, lang, sense)
	if err != nil {
		return curriculumSense{}, err
	}
	return curriculumSense{
		Sense: hit.Target.ID, Lemma: hit.Target.Lemma, Gloss: hit.Target.Gloss,
		PartOfSpeech: hit.PartOfSpeech, RegisterNote: hit.RegisterNote,
	}, nil
}

// curriculumFor uses bounded neighborhoods of observed vocabulary. Without
// observations the scene planner can choose a natural expression via lookup.
func curriculumFor(ctx context.Context, db, lex *sql.DB, lang string) (curriculum, error) {
	var c curriculum
	p, err := database.LearnerForGeneration(ctx, db, lang)
	if err != nil {
		return c, err
	}
	c.Learner = p
	switch {
	case p.RatedSenses == 0:
		c.Guidance = "No recall ratings are available. Choose everyday language and introduce one clear sense. Exposure alone does not establish mastery."
	case p.DifficultSenses*3 >= p.RatedSenses:
		c.Guidance = "Many rated senses have low recall ratings. Reuse familiar language, introduce at most one new sense, and offer a natural contrast when useful."
	case p.KnownSenses*2 >= p.RatedSenses:
		c.Guidance = "Use self-reported known senses as context for one or two related new senses. Keep the exchange natural and check the exact meaning."
	default:
		c.Guidance = "Use observed expressions as context and introduce one related new sense. Unrated exposure does not establish mastery."
	}
	neighbors, err := database.LearnerNeighbors(ctx, lex, lang, p)
	if err != nil {
		return c, err
	}
	normal, contrast := make(map[string]curriculumSense), make(map[string]curriculumSense)
	for _, n := range neighbors {
		s := curriculumSense{
			Sense: n.Sense, Lemma: n.Lemma, Gloss: n.Gloss, PartOfSpeech: n.PartOfSpeech,
			RegisterNote: n.RegisterNote, Anchor: n.Anchor, Relation: n.Relation, Score: n.Score,
		}
		if !usableCurriculumSense(s) {
			continue
		}
		if s.Relation == "antonym" {
			keepCurriculumSense(contrast, s)
		} else {
			keepCurriculumSense(normal, s)
		}
	}
	c.Candidates = rankedCurriculum(normal, 8)
	c.Contrasts = rankedCurriculum(contrast, 4)
	return c, nil
}

func usableCurriculumSense(s curriculumSense) bool {
	return s.Sense != "" && s.Lemma != "" && s.Gloss != "" &&
		utf8.RuneCountInString(s.Lemma) <= 32 && utf8.RuneCountInString(s.Gloss) <= 300 &&
		!strings.HasPrefix(s.Sense, "manual:")
}

func keepCurriculumSense(dst map[string]curriculumSense, s curriculumSense) {
	old, ok := dst[s.Sense]
	if !ok || s.Score > old.Score || (s.Score == old.Score && s.Anchor < old.Anchor) {
		dst[s.Sense] = s
	}
}

func rankedCurriculum(src map[string]curriculumSense, limit int) []curriculumSense {
	out := make([]curriculumSense, 0, len(src))
	for _, s := range src {
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b curriculumSense) int {
		if d := cmp.Compare(b.Score, a.Score); d != 0 {
			return d
		}
		return cmp.Compare(a.Sense, b.Sense)
	})
	// One dictionary synset can contribute many spellings of the same
	// definition. Offer a range of anchors before offering second choices
	// for any one anchor. Keep the best scoring representative of each
	// definition in this planning window, without merging dictionary IDs.
	type definition struct{ gloss, pos string }
	used := make(map[definition]bool)
	depth := make(map[string]int)
	ranks := make(map[string]int)
	choices := out[:0]
	for _, candidate := range out {
		key := definition{candidate.Gloss, candidate.PartOfSpeech}
		if used[key] {
			continue
		}
		used[key] = true
		ranks[candidate.Sense] = depth[candidate.Anchor]
		depth[candidate.Anchor]++
		choices = append(choices, candidate)
	}
	slices.SortStableFunc(choices, func(a, b curriculumSense) int {
		return cmp.Compare(ranks[a.Sense], ranks[b.Sense])
	})
	return choices[:min(len(choices), limit)]
}
