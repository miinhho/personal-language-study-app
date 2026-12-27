package learner

import (
	"context"
	"database/sql"

	"github.com/miinhho/personal-language-study-app/backend/internal/lexicon"
)

// LearnerNeighbor is a dictionary sense connected to an observed sense.
type LearnerNeighbor struct {
	Sense, Lemma, Gloss string
	Score               float64
}

// LearnerNeighbors bounds work to the stored neighborhoods of observed
// vocabulary.
func LearnerNeighbors(ctx context.Context, lex *sql.DB, lang string, p LearnerProfile) ([]LearnerNeighbor, error) {
	// An antonym can also be an embedding neighbor. Collect explicit antonyms
	// across all anchors before selecting ordinary neighbors, including links
	// outside the limited contrast window.
	antonyms := make(map[string]bool)
	for _, anchor := range p.Anchors {
		rows, err := lex.QueryContext(ctx, `SELECT target FROM relations
		    WHERE source=? AND kind='antonym'`, anchor.Sense)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var target string
			if err := rows.Scan(&target); err != nil {
				rows.Close()
				return nil, err
			}
			antonyms[target] = true
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	var result []LearnerNeighbor
	for _, anchor := range p.Anchors {
		var vector []byte
		err := lex.QueryRowContext(ctx, "SELECT vector FROM embeddings WHERE sense=?", anchor.Sense).Scan(&vector)
		if err != nil && err != sql.ErrNoRows {
			return nil, err
		}
		for _, filter := range []string{"r.kind='embedding'", "r.kind IN ('synonym','similar','related','also','hypernym')"} {
			// Read a bounded pool, skipping exposed and reserved senses before
			// taking the best 16 members of each relation family.
			query := `SELECT s.id,s.lemma,s.gloss,r.kind,r.score,e.vector
			    FROM relations r JOIN senses s ON s.id=r.target
                LEFT JOIN embeddings e ON e.sense=s.id
			    WHERE r.source=? AND s.lang=? AND ` + filter + `
			    ORDER BY r.score DESC,s.id,r.kind LIMIT 64`
			rows, err := lex.QueryContext(ctx, query, anchor.Sense, lang)
			if err != nil {
				return nil, err
			}
			count := 0
			for rows.Next() {
				var s LearnerNeighbor
				var blob []byte
				var relation string
				if err := rows.Scan(&s.Sense, &s.Lemma, &s.Gloss, &relation, &s.Score, &blob); err != nil {
					rows.Close()
					return nil, err
				}
				if p.Seen[s.Sense] || p.Reserved[s.Sense] || antonyms[s.Sense] {
					continue
				}
				if similarity, ok := lexicon.Cosine(vector, blob); ok {
					s.Score = similarity
				}
				if relation != "embedding" {
					s.Score = min(1, s.Score+0.04)
				}
				result = append(result, s)
				count++
				if count == 16 {
					break
				}
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return nil, err
			}
		}
	}
	return result, nil
}
