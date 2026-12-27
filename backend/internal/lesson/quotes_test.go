package lesson

import (
	"testing"
)

func TestPhraseCaseAndCoordinates(t *testing.T) {
	if _, _, _, err := phraseRange("Go go", "GO", nil); err == nil {
		t.Fatal("ambiguous quote")
	}
	if _, _, _, err := phraseRange("Go", "go", new(0)); err == nil {
		t.Fatal("explicit coordinates must match")
	}
	if lo, hi, q, err := phraseRange("🚆 go home", "Go home", nil); err != nil || lo != 3 || hi != 10 || q != "go home" {
		t.Fatal(lo, hi, q, err)
	}
}
