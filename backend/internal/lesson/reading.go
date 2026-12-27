package lesson

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/miinhho/personal-language-study-app/backend/internal/lexicon"
	"golang.org/x/text/unicode/norm"
)

var kanjiRun = regexp.MustCompile(`\p{Han}+`)

// A kana-only line supplies its own pronunciation. Allow phonetic spelling
// of particles and merged sounds. Long vowel marks need vowel context, so
// leave ambiguous expansions to the bilingual reviewer.
var phoneticKana = strings.NewReplacer("は", "わ", "へ", "え", "を", "お", "ぢ", "じ", "づ", "ず")

func kanaSound(s string) string {
	return phoneticKana.Replace(strings.Map(func(r rune) rune {
		if unicode.IsPunct(r) || unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s))
}

func foldKana(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'ァ' && r <= 'ヶ' {
			return r - ('ァ' - 'ぁ')
		}
		return r
	}, norm.NFKC.String(s))
}

// CheckReading only diagnoses a mismatch when the spelling and both reading
// boundaries are unambiguous. Unresolved spans stay with the bilingual reviewer.
func CheckReading(ctx context.Context, db *sql.DB, path, text, reading string) error {
	text, reading = foldKana(text), foldKana(reading)
	if Kana(text) && !strings.ContainsAny(text+reading, "ー〜～") {
		if kanaSound(text) != kanaSound(reading) {
			return Invalid(path, "kana pronunciation %q does not match the written line %q", reading, text)
		}
		return nil
	}
	written := strings.FieldsFunc(text, unicode.IsPunct)
	// Spaces can mark breath or word boundaries in the reading. Keep the
	// written form intact so spaced kanji never become a new compound.
	spoken := strings.FieldsFunc(strings.Join(strings.Fields(reading), ""), unicode.IsPunct)
	if len(written) != len(spoken) {
		return nil
	}
	for i, clause := range written {
		// Digits, counters and Latin abbreviations need contextual expansion.
		if strings.ContainsFunc(clause, func(r rune) bool {
			return !unicode.In(r, unicode.Han, unicode.Hiragana) && r != 'ー'
		}) {
			continue
		}
		runs := kanjiRun.FindAllStringIndex(clause, -1)
		for j, run := range runs {
			word := clause[run[0]:run[1]]
			if utf8.RuneCountInString(word) < 2 {
				continue
			}
			start, end := 0, len(clause)
			if j > 0 {
				start = runs[j-1][1]
			}
			if j+1 < len(runs) {
				end = runs[j+1][0]
			}
			left, right := clause[start:run[0]], clause[run[1]:end]
			if (start == 0 && !strings.HasPrefix(spoken[i], left)) || (end == len(clause) && !strings.HasSuffix(spoken[i], right)) {
				continue
			}
			actual := anchoredReading(clause, spoken[i], left, right)
			if actual == "" {
				continue
			}
			_, width := utf8.DecodeRuneInString(right)
			expected, err := lexicon.WrittenReading(ctx, db, word, right[:width])
			if err != nil {
				return err
			}
			if expected != "" && foldKana(expected) != actual {
				return Invalid(path, "%q is read %q in the dictionary, but the line gives %q. Check the exact spelling and reading together", word, expected, actual)
			}
		}
	}
	return nil
}

func anchoredReading(text, reading, left, right string) string {
	for _, anchor := range []string{left, right} {
		if anchor != "" && (!uniqueAnchor(text, anchor) || !uniqueAnchor(reading, anchor)) {
			return ""
		}
	}
	lo, hi := strings.Index(reading, left)+len(left), strings.LastIndex(reading, right)
	if lo >= hi {
		return ""
	}
	return reading[lo:hi]
}

func uniqueAnchor(s, anchor string) bool {
	first := strings.Index(s, anchor)
	return first >= 0 && first == strings.LastIndex(s, anchor)
}
