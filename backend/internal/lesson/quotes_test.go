package lesson

import (
	"testing"
)

func TestPhraseCaseAndCoordinates(t *testing.T) {
	if _, _, _, err := PhraseRange("en", "Go go", "GO", nil); err == nil {
		t.Fatal("ambiguous quote")
	}
	if _, _, _, err := PhraseRange("en", "Go", "go", new(0)); err == nil {
		t.Fatal("explicit coordinates must match")
	}
	if lo, hi, q, err := PhraseRange("en", "🚆 go home", "Go home", nil); err != nil || lo != 3 || hi != 10 || q != "go home" {
		t.Fatal(lo, hi, q, err)
	}
}

func TestCardRangePreservesCompleteWords(t *testing.T) {
	for _, tc := range []struct {
		lang, text, surface string
		accepted            bool
	}{
		{"en", "🚆 train", "rain", false},
		{"en", "training", "train", false},
		{"en", "🚆 train's late.", "train", true},
		{"en", "check-in", "check-in", true},
		{"en", "cafe\u0301", "cafe", false},
		{"ja", "急いで行こう。", "急いで", true},
	} {
		if _, _, err := CardRange(tc.lang, tc.text, tc.surface, nil); (err == nil) != tc.accepted {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}
