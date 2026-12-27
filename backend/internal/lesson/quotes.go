package lesson

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Resolve UTF-16 coordinates without normalizing the quoted speech.
func QuoteRange(text, surface string, start *int) (int, int, error) {
	if surface == "" || !utf8.ValidString(surface) || !utf8.ValidString(text) || strings.TrimSpace(surface) != surface {
		return 0, 0, errors.New("surface must be a nonempty exact quote")
	}
	units := utf16.Encode([]rune(text))
	quote := utf16.Encode([]rune(surface))
	if start != nil {
		i := *start
		if i < 0 || i > len(units)-len(quote) || !slices.Equal(units[i:i+len(quote)], quote) {
			return 0, 0, errors.New("start does not match the exact UTF-16 quote")
		}
		return i, i + len(quote), nil
	}
	match := -1
	for i := 0; i <= len(units)-len(quote); i++ {
		if slices.Equal(units[i:i+len(quote)], quote) {
			if match >= 0 {
				return 0, 0, errors.New("quote occurs more than once; specify UTF-16 start")
			}
			match = i
		}
	}
	if match < 0 {
		return 0, 0, errors.New("quote does not occur in text")
	}
	return match, match + len(quote), nil
}

// The writer can capitalize a phrase as a standalone card. Resolve only
// unambiguous ASCII case differences without changing the original utterance,
// dictionary words, or any explicit coordinates. Review and store the exact slice.
func phraseRange(text, surface string, start *int) (int, int, string, error) {
	lo, hi, err := QuoteRange(text, surface, start)
	if err == nil || start != nil {
		return lo, hi, surface, err
	}
	fold := func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}
	lo, hi, err = QuoteRange(strings.Map(fold, text), strings.Map(fold, surface), nil)
	if err != nil {
		return 0, 0, "", err
	}
	units := utf16.Encode([]rune(text))
	return lo, hi, string(utf16.Decode(units[lo:hi])), nil
}
