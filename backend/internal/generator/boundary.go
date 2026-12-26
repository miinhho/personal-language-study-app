package generator

import (
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// englishUsageBoundary checks the UTF-16 range after the practice has been
// validated. Apostrophes and hyphens join word characters on either side.
func englishUsageBoundary(text string, start, end int) bool {
	units := utf16.Encode([]rune(text))
	if start < 0 || end <= start || end > len(units) {
		return false
	}
	left := string(utf16.Decode(units[:start]))
	selected := string(utf16.Decode(units[start:end]))
	right := string(utf16.Decode(units[end:]))
	first, _ := utf8.DecodeRuneInString(selected)
	last, _ := utf8.DecodeLastRuneInString(selected)
	return !(englishWordRune(first) && joinedWordOnLeft(left)) &&
		!(englishWordRune(last) && joinedWordOnRight(right))
}

func englishWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) || r == '_'
}

func englishJoiner(r rune) bool {
	return r == '\'' || r == '’' || r == '-' || r == '‐' || r == '‑'
}

func joinedWordOnLeft(text string) bool {
	r, n := utf8.DecodeLastRuneInString(text)
	if englishJoiner(r) {
		r, _ = utf8.DecodeLastRuneInString(text[:len(text)-n])
	}
	return englishWordRune(r)
}

func joinedWordOnRight(text string) bool {
	r, n := utf8.DecodeRuneInString(text)
	if englishJoiner(r) {
		r, _ = utf8.DecodeRuneInString(text[n:])
	}
	return englishWordRune(r)
}
