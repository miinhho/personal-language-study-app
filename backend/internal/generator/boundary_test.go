package generator

import (
	"strings"
	"testing"
	"unicode/utf16"
)

func TestEnglishUsageBoundary(t *testing.T) {
	for _, tc := range []struct {
		text, surface string
		want          bool
	}{
		{"Our train!", "train", true},
		{"Our trains!", "trains", true},
		{"The last train", "last train", true},
		{"'train'", "train", true},
		{"🚆 train!", "train", true},
		{"training", "train", false},
		{"retrain", "train", false},
		{"train_station", "train", false},
		{"train-station", "train", false},
		{"train’s", "train", false},
		{"étrain", "train", false},
	} {
		t.Run(tc.text, func(t *testing.T) {
			pos := strings.Index(tc.text, tc.surface)
			start := len(utf16.Encode([]rune(tc.text[:pos])))
			end := start + len(utf16.Encode([]rune(tc.surface)))
			if got := englishUsageBoundary(tc.text, start, end); got != tc.want {
				t.Fatalf("boundary = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestParseRejectsPartialEnglishWord(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	input := strings.Replace(draft, "Our train!", "Our training!", 1)
	_, err := Parse(ctx, lex, strings.NewReader(input), "en")
	if err == nil || !strings.Contains(err.Error(), "cuts through an English word") {
		t.Fatalf("expected partial word rejection, got %v", err)
	}
	if _, err := Parse(ctx, lex, strings.NewReader(draft), "en"); err != nil {
		t.Fatalf("complete word rejected: %v", err)
	}
}
