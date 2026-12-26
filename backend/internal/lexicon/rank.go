// Package lexicon ranks dictionary senses independently of storage and transport.
package lexicon

import (
	"cmp"
	"encoding/binary"
	"errors"
	"math"
	"slices"
)

// Concepts come from the pipeline's read-only artifact, never from model output.
type Sense struct {
	ID       string   `json:"id"`
	Lemma    string   `json:"lemma"`
	Gloss    string   `json:"gloss"`
	Reading  string   `json:"reading,omitempty"`
	Relation string   `json:"relation,omitempty"`
	Score    float64  `json:"score,omitempty"`
	CueScore *float64 `json:"cueScore,omitempty"`
}

type Candidate struct {
	Sense  Sense
	Vector []byte
}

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

// Rank scores all matches before paging, preserving dictionary order on ties.
func Rank(matches []Candidate, blobs [][]byte, offset int) ([]Sense, error) {
	cues := make([]vector, len(blobs))
	for i, blob := range blobs {
		v, err := decodeVector(blob)
		if err != nil {
			return nil, err
		}
		cues[i] = v
	}
	hits := make([]Sense, 0, len(matches))
	for _, match := range matches {
		s, blob := match.Sense, match.Vector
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

	score := func(s Sense) float64 {
		if s.CueScore == nil {
			return math.Inf(-1)
		}
		return *s.CueScore
	}
	slices.SortStableFunc(hits, func(a, b Sense) int { return cmp.Compare(score(b), score(a)) })
	page := hits[min(len(hits), offset):]
	return page[:min(len(page), 50)], nil
}
