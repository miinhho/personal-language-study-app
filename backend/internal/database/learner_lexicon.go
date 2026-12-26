package database

import (
	"context"
	"database/sql"
	"encoding/binary"
	"math"
)

// LearnerNeighbor is a dictionary sense connected to an observed sense.
type LearnerNeighbor struct {
	Sense, Lemma, Gloss, Anchor, Relation string
	PartOfSpeech, RegisterNote            string
	Score                                 float64
}

// LearnerNeighbors bounds work to the stored neighborhoods of observed
// vocabulary. A missing optional relation or embedding table is supported by
// older dictionaries and small test dictionaries.
func LearnerNeighbors(ctx context.Context, lex *sql.DB, lang string, p LearnerProfile) ([]LearnerNeighbor, error) {
	var hasRelations, hasVectors, hasHints bool
	err := lex.QueryRowContext(ctx, `SELECT
	    EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='relations'),
	    EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='embeddings'),
	    EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='usage_hints')`).Scan(&hasRelations, &hasVectors, &hasHints)
	if err != nil || !hasRelations {
		return nil, err
	}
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
		if hasVectors {
			err = lex.QueryRowContext(ctx, "SELECT vector FROM embeddings WHERE sense=?", anchor.Sense).Scan(&vector)
			if err != nil && err != sql.ErrNoRows {
				return nil, err
			}
		}
		for _, filter := range []string{"r.kind='embedding'", "r.kind IN ('synonym','similar','related','also','hypernym')", "r.kind='antonym'"} {
			vectorSQL, join := "NULL", ""
			hintSQL := "'',''"
			if hasHints {
				hintSQL = "COALESCE(h.part_of_speech,''),COALESCE(h.register_note,'')"
				join += " LEFT JOIN usage_hints h ON h.sense=s.id"
			}
			if hasVectors && len(vector) != 0 {
				vectorSQL = "e.vector"
				join += " LEFT JOIN embeddings e ON e.sense=s.id"
			}
			// Read a bounded pool, skipping exposed and reserved senses before
			// taking the best 16 members of each relation family.
			query := `SELECT s.id,s.lemma,s.gloss,r.kind,r.score,` + vectorSQL + "," + hintSQL + `
			    FROM relations r JOIN senses s ON s.id=r.target` + join + `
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
				if err := rows.Scan(&s.Sense, &s.Lemma, &s.Gloss, &s.Relation, &s.Score, &blob, &s.PartOfSpeech, &s.RegisterNote); err != nil {
					rows.Close()
					return nil, err
				}
				if p.Seen[s.Sense] || p.Reserved[s.Sense] ||
					(s.Relation != "antonym" && antonyms[s.Sense]) {
					continue
				}
				s.Anchor = anchor.Sense
				if similarity, ok := learnerCosine(vector, blob); ok {
					s.Score = similarity
				}
				if s.Relation != "embedding" && s.Relation != "antonym" {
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

// Dictionary embeddings are normalized 384-dimensional float32 vectors.
// Missing or invalid vectors leave the stored relation score as the fallback.
func learnerCosine(a, b []byte) (float64, bool) {
	if len(a) != 384*4 || len(b) != len(a) {
		return 0, false
	}
	var dot, aa, bb float64
	for i := 0; i < len(a); i += 4 {
		x := float64(math.Float32frombits(binary.LittleEndian.Uint32(a[i:])))
		y := float64(math.Float32frombits(binary.LittleEndian.Uint32(b[i:])))
		dot += x * y
		aa += x * x
		bb += y * y
	}
	if math.IsNaN(dot) || math.IsInf(dot, 0) || math.Abs(aa-1) > 1e-4 || math.Abs(bb-1) > 1e-4 {
		return 0, false
	}
	return max(-1, min(1, dot/math.Sqrt(aa*bb))), true
}
