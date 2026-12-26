package generator

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"math"
	"slices"
)

// The pipeline stores unit-normalized E5 embeddings as little-endian float32.
type vector [384]float64

func decodeVector(blob []byte) (vector, error) {
	var v vector
	if len(blob) != 4*len(v) {
		return v, errors.New("expected a 384-dimensional dictionary vector")
	}
	var norm float64
	for i := range v {
		v[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(blob[i*4:])))
		norm += v[i] * v[i]
	}
	if math.IsNaN(norm) || math.Abs(norm-1) > 1e-4 {
		return v, errors.New("invalid dictionary vector norm")
	}
	return v, nil
}

func cueVectors(ctx context.Context, db *sql.DB, q Lookup) ([]vector, error) {
	// A dictionary built without neighbors.py still supports normal lookup.
	var available bool
	err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='embeddings')").Scan(&available)
	if err != nil || !available {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `WITH cue(id) AS (
	    SELECT ?2 UNION SELECT id FROM senses WHERE lang=?1 AND lemma IN (?2,?3)
	)
	SELECT e.vector FROM cue c CROSS JOIN senses s ON s.id=c.id
	CROSS JOIN embeddings e ON e.sense=s.id WHERE s.lang=?1`, q.Lang, q.Cue, folded(q.Lang, q.Cue))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cues []vector
	for rows.Next() {
		var blob []byte
		if err := rows.Scan(&blob); err != nil {
			return nil, err
		}
		v, err := decodeVector(blob)
		if err != nil {
			return nil, err
		}
		cues = append(cues, v)
	}
	return cues, rows.Err()
}

func rankedSenses(ctx context.Context, db *sql.DB, q Lookup, cues []vector) ([]Sense, error) {
	// Score all matches before paging. A useful cue may be absent from the
	// materialized neighbor list even if the dictionary has both vectors.
	rows, err := db.QueryContext(ctx, lemmaMatches+`(SELECT vector FROM embeddings WHERE sense=s.id)`+lemmaOrder,
		q.Lang, q.Lemma, folded(q.Lang, q.Lemma))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hits := []Sense{}
	for rows.Next() {
		var s Sense
		var blob []byte
		if err := rows.Scan(&s.ID, &s.Lemma, &s.Gloss, &s.Reading, &blob); err != nil {
			return nil, err
		}
		if blob != nil {
			v, err := decodeVector(blob)
			if err != nil {
				return nil, err
			}
			best := math.Inf(-1)
			for j := range cues {
				var dot float64
				for i, x := range v {
					dot += x * cues[j][i]
				}
				best = max(best, dot)
			}
			s.CueScore = &best
		}
		hits = append(hits, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	score := func(s Sense) float64 {
		if s.CueScore == nil {
			return math.Inf(-1)
		}
		return *s.CueScore
	}
	slices.SortStableFunc(hits, func(a, b Sense) int { return cmp.Compare(score(b), score(a)) })
	page := hits[min(len(hits), q.Offset):]
	return page[:min(len(page), 50)], nil
}
