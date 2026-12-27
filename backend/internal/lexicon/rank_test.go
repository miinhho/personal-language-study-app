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
