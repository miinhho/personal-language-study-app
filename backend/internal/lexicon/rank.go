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
type vector [384]float32

func decodeVector(blob []byte) (vector, error) {
	var v vector
	if len(blob) != 2*len(v) {
		return v, errors.New("expected 384 binary16 values")
	}
	var squared float32
	for i := range v {
		x := float16.Frombits(binary.LittleEndian.Uint16(blob[i*2:])).Float32()
		v[i] = x
		squared += x * x
	}
	// Binary16 rounding contributes about 2^-10 to squared norm error,
	// in addition to encoder and float32 accumulation error.
	if math.IsNaN(float64(squared)) || math.Abs(float64(squared)-1) > 1.1e-3 {
		return v, errors.New("invalid dictionary vector norm")
	}
	norm := float32(math.Sqrt(float64(squared)))
	for i := range v {
		v[i] /= norm
	}
	return v, nil
}

func (v *vector) dot(other *vector) float64 {
	var sum float32
	for i, x := range v {
		sum += x * other[i]
	}
	return float64(max(-1, min(1, sum)))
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
	return left.dot(&right), true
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
