package lesson

import (
	"errors"
	"slices"
	"strings"
	"unicode"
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

// CardRange applies to authored cards, never to the user's manual selections.
// Japanese words can be adjacent without separators. In English a dictionary
// match inside a run of letters (e.g. rain in train) is not a usable card.
func CardRange(lang, text, surface string, start *int) (int, int, error) {
	lo, hi, err := QuoteRange(text, surface, start)
	if err != nil || lang != "en" {
		return lo, hi, err
	}
	var previous rune
	offset := 0
	for _, r := range text {
		if (offset == lo || offset == hi) && unicode.Is(unicode.Latin, previous) && (unicode.Is(unicode.Latin, r) || unicode.IsMark(r)) {
			return 0, 0, errors.New("quote cuts through an English word")
		}
		if offset >= hi {
			break
		}
		offset += utf16.RuneLen(r)
		previous = r
	}
	return lo, hi, nil
}

// PhraseRange allows capitalization of a standalone phrase. Resolve only
// unambiguous ASCII case differences without changing the original utterance,
// dictionary words, or any explicit coordinates. Review and store the exact slice.
func PhraseRange(lang, text, surface string, start *int) (int, int, string, error) {
	lo, hi, err := CardRange(lang, text, surface, start)
	if err == nil || start != nil {
		return lo, hi, surface, err
	}
	fold := func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}
	lo, hi, err = CardRange(lang, strings.Map(fold, text), strings.Map(fold, surface), nil)
	if err != nil {
		return 0, 0, "", err
	}
	units := utf16.Encode([]rune(text))
	return lo, hi, string(utf16.Decode(units[lo:hi])), nil
}
