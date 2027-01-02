package lexicon_test

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/lexicon"
)

func TestCosineAndCueRankingUseSameEmbeddingFormat(t *testing.T) {
	vector := func(x, y float32) []byte {
		blob := make([]byte, 384*4)
		binary.LittleEndian.PutUint32(blob, math.Float32bits(x))
		binary.LittleEndian.PutUint32(blob[4:], math.Float32bits(y))
		return blob
	}
	a, b := vector(1, 0), vector(-0.6, 0.8)
	if score, ok := lexicon.Cosine(a, b); !ok || math.Abs(score+0.6) > 1e-6 {
		t.Fatalf("cosine=%f valid=%t", score, ok)
	}
	for _, bad := range [][]byte{nil, a[:4], vector(0, 0), vector(float32(math.NaN()), 0)} {
		if _, ok := lexicon.Cosine(a, bad); ok {
			t.Fatal("invalid optional vector should fall back to the relation score")
		}
		if _, err := lexicon.Rank([]lexicon.Candidate{{Vector: a}}, [][]byte{bad}, 0); err == nil {
			t.Fatal("an explicit invalid cue must fail ranking")
		}
	}
}

func TestHalfPrecisionCueRanking(t *testing.T) {
	// NumPy <f2 rounds both first components to -0.60009765625.
	// Their raw dot products tie, but the shorter vector is closer to the cue.
	half := func(first, last uint16) []byte {
		v := make([]byte, 384*2)
		binary.LittleEndian.PutUint16(v, first)
		binary.LittleEndian.PutUint16(v[len(v)-2:], last)
		return v
	}
	cue := half(0xbc00, 0)
	longer, shorter := half(0xb8cd, 0x3a67), half(0xb8cd, 0x3a66)
	hits, err := lexicon.Rank([]lexicon.Candidate{
		{Sense: lexicon.Sense{ID: "longer"}, Vector: longer},
		{Sense: lexicon.Sense{ID: "shorter"}, Vector: shorter},
	}, [][]byte{cue}, 0)
	want := 0.60009765625 / math.Hypot(0.60009765625, 0.7998046875)
	if err != nil || len(hits) != 2 || hits[0].ID != "shorter" ||
		hits[0].CueScore == nil || math.Abs(*hits[0].CueScore-want) > 1e-12 {
		t.Fatalf("expected normalized half-precision scores, got %v, %v", hits, err)
	}
	if score, ok := lexicon.Cosine(shorter, cue); !ok || math.Abs(score-want) > 1e-12 {
		t.Fatalf("cosine=%f valid=%t", score, ok)
	}
	for _, bad := range [][]byte{cue[:len(cue)-1], half(0x7e00, 0), half(0xfc00, 0), half(0x3bfe, 0)} {
		if _, ok := lexicon.Cosine(cue, bad); ok {
			t.Fatal("accepted corrupt half-precision vector")
		}
		if _, err := lexicon.Rank([]lexicon.Candidate{{Vector: bad}}, [][]byte{cue}, 0); err == nil {
			t.Fatal("ranked corrupt half-precision candidate")
		}
	}
}
