// Package lexicon queries the pipeline dictionary and ranks matching senses.
package lexicon

import (
	"cmp"
	"encoding/binary"
	"errors"
	"math"
	"slices"

	"github.com/x448/float16"
)

// Concepts come from the pipeline's read-only artifact, never from model output.
type Sense struct {
	ID           string   `json:"id"`
	Lemma        string   `json:"lemma"`
	Gloss        string   `json:"gloss"`
	Reading      string   `json:"reading,omitempty"`
	PartOfSpeech string   `json:"partOfSpeech,omitempty"`
	Relation     string   `json:"relation,omitempty"`
	Score        float64  `json:"score,omitempty"`
	CueScore     *float64 `json:"cueScore,omitempty"`
}

type Candidate struct {
	Sense  Sense
	Vector []byte
}

// The pipeline stores unit-normalized E5 embeddings in little-endian order.
type vector struct {
	values      [384]float64
	normSquared float64
}

func decodeVector(blob []byte) (vector, error) {
	var v vector
	tolerance := 1e-4
	switch len(blob) {
	case 2 * len(v.values):
		// Binary16 rounding contributes up to 2^-11 relative error to the
		// norm, or about 2^-10 to its square, on top of the encoder tolerance.
		tolerance = 1.1e-3
		for i := range v.values {
			bits := binary.LittleEndian.Uint16(blob[i*2:])
			v.values[i] = float64(float16.Frombits(bits).Float32())
		}
	case 4 * len(v.values):
		for i := range v.values {
			v.values[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(blob[i*4:])))
		}
	default:
		return v, errors.New("expected a 384-dimensional dictionary vector")
	}
	for _, x := range v.values {
		v.normSquared += x * x
	}
	if math.IsNaN(v.normSquared) || math.Abs(v.normSquared-1) > tolerance {
		return v, errors.New("invalid dictionary vector norm")
	}
	// Rank takes dot products directly. Remove binary16 rounding drift once
	// per vector, preserving the scores of existing float32 dictionaries.
	if len(blob) == 2*len(v.values) {
		norm := math.Sqrt(v.normSquared)
		for i := range v.values {
			v.values[i] /= norm
		}
		v.normSquared = 1
	}
	return v, nil
}

func (v *vector) dot(other *vector) float64 {
	var sum float64
	for i, x := range v.values {
		sum += x * other.values[i]
	}
	return sum
}

// Cosine reports whether both embeddings are usable. A missing or damaged
// optional embedding lets the caller fall back to a stored relation score.
func Cosine(a, b []byte) (float64, bool) {
	left, err := decodeVector(a)
	if err != nil {
		return 0, false
	}
	right, err := decodeVector(b)
	if err != nil {
		return 0, false
	}
	score := left.dot(&right) / math.Sqrt(left.normSquared*right.normSquared)
	return max(-1, min(1, score)), true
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
				best = max(best, v.dot(&cues[j]))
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
