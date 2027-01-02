package lesson

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/miinhho/personal-language-study-app/backend/internal/lexicon"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// Align consumes annotated and original in lockstep. The model quotes the
// written unit it read and never has to count UTF-16 offsets.
func Align(line *wire.Line, annotated string) error {
	text := line.Text
	groups := wire.Rubies{}
	offset := 0
	for text != "" {
		c, size := utf8.DecodeRuneInString(text)
		if strings.HasPrefix(annotated, text[:size]) {
			text, annotated = text[size:], annotated[size:]
			offset += utf16.RuneLen(c)
			continue
		}
		rest, open := strings.CutPrefix(annotated, "[")
		group, after, closed := strings.Cut(rest, "]")
		base, kana, sep := strings.Cut(group, "|")
		if !open || !closed || !sep || base == "" || !strings.HasPrefix(text, base) {
			if open && closed && sep && kana != "" && Kana(kana) && strings.HasPrefix(text, kana) {
				return fmt.Errorf("the original already spells %q in kana at UTF-16 offset %d. Replace [%s] with literal %q in annotated, leaving text unchanged", kana, offset, group, kana)
			}
			return fmt.Errorf("expected exact original %.24q at UTF-16 offset %d, found %.24q in annotated. Use only the written spelling inside [base|hiragana]", text, offset, annotated)
		}
		span, err := annotatedSpan(base, kana, offset)
		if err != nil {
			return err
		}
		groups = append(groups, span)
		offset += len(utf16.Encode([]rune(base)))
		text, annotated = text[len(base):], after
	}
	if annotated != "" {
		return fmt.Errorf("unexpected content after original text")
	}
	candidate := *line
	candidate.Ruby = groups
	reading, err := candidate.AlignedReading()
	if err != nil {
		return err
	}
	line.Reading, line.Ruby = reading, groups
	return nil
}

// A quoted word can include literal kana on either side of its written
// stem. Peel off only exact matches. Never search inside the pronunciation
// for a boundary between two stems.
func annotatedSpan(base, kana string, offset int) (wire.Ruby, error) {
	isKana := func(c rune) bool { return c >= 'ぁ' && c <= 'ゖ' }
	left := strings.TrimLeftFunc(base, isKana)
	stem := strings.TrimRightFunc(left, isKana)
	prefix, suffix := base[:len(base)-len(left)], left[len(stem):]
	inner, ok := strings.CutPrefix(kana, prefix)
	inner, tail := strings.CutSuffix(inner, suffix)
	if !ok || !tail || stem == "" || strings.IndexFunc(stem, isKana) >= 0 {
		return wire.Ruby{}, fmt.Errorf("in [%s|%s] keep literal kana outside brackets and mark each written stem separately", base, kana)
	}
	start := offset + utf8.RuneCountInString(prefix)
	return wire.Ruby{Start: start, End: start + len(utf16.Encode([]rune(stem))), Kana: inner}, nil
}

// Recreate the writer's representation when reviewing an existing validated practice.
func annotate(line wire.Line) string {
	units := utf16.Encode([]rune(line.Text))
	var annotated strings.Builder
	from := 0
	for _, r := range line.Ruby {
		annotated.WriteString(string(utf16.Decode(units[from:r.Start])))
		fmt.Fprintf(&annotated, "[%s|%s]", string(utf16.Decode(units[r.Start:r.End])), r.Kana)
		from = r.End
	}
	annotated.WriteString(string(utf16.Decode(units[from:])))
	return annotated.String()
}

func (l Line) resolveReading(ctx context.Context, db *sql.DB, lang, path string, legacy bool, line *wire.Line) error {
	if lang == "en" {
		if l.Reading != "" || l.Annotated != "" {
			return Invalid(path, "omit Japanese reading fields for English")
		}
		return nil
	}
	if legacy {
		if l.Annotated != "" || !Kana(l.Reading) {
			return Invalid(path+".reading", "expected the original kana reading")
		}
		return CheckReading(ctx, db, path+".reading", l.Text, l.Reading)
	}
	if l.Reading != "" || l.Annotated == "" {
		return Invalid(path+".annotated", "supply annotated instead of reading for Japanese")
	}
	if err := Align(line, l.Annotated); err != nil {
		return Invalid(path+".annotated", "%v", err)
	}
	return CheckAlignedReading(ctx, db, path+".annotated", *line)
}

// CheckAlignedReading uses only readings attested for this exact written
// form and sense. An inflection must never inherit its lemma's pronunciation.
func CheckAlignedReading(ctx context.Context, db *sql.DB, path string, line wire.Line) error {
	// Compound words without a dictionary card still need pronunciation checks.
	// Use the submitted alignment, never search for kana anchors in the reading.
	units := utf16.Encode([]rune(line.Text))
	for _, u := range line.Uses {
		if !kanjiRun.MatchString(u.Surface) {
			continue
		}
		// A single unit after a numeral may undergo sound changes (3分).
		// JMdict can tag it as a noun. Don't exempt the next word (第2会場).
		if u.Start > 0 && unicode.IsDigit(rune(units[u.Start-1])) && utf8.RuneCountInString(u.Surface) == 1 {
			continue
		}
		expected, err := lexicon.SenseReading(ctx, db, u.Surface, u.Sense)
		if err != nil {
			return fmt.Errorf("check reading for %q: %w", u.Surface, err)
		}
		actual := line.ReadingFor(u)
		if expected == "" {
			if u.End > 0 && u.End < len(units) && unicode.Is(unicode.Hiragana, rune(units[u.End])) {
				end := u.End + 1
				for end < len(units) && unicode.Is(unicode.Hiragana, rune(units[end])) {
					end++
				}
				suffix := string(utf16.Decode(units[u.End:end]))
				full, err := lexicon.ExtendedStem(ctx, db, u.Surface, u.Sense, foldKana(actual), suffix)
				if err != nil {
					return fmt.Errorf("check stem %q: %w", u.Surface, err)
				}
				if full != "" {
					boundary, err := lexicon.AuxiliaryBoundary(line.Text, u.End, u.Start+len(utf16.Encode([]rune(full))))
					if err != nil {
						return err
					}
					if boundary {
						return Invalid(path, "check the stem %q in context. Look up %q and verify the full range, sense and reading", u.Surface, full)
					}
				}
			}
			conflict, err := lexicon.ConflictingInflection(ctx, db, u.Surface, u.Sense, foldKana(actual))
			if err != nil {
				return fmt.Errorf("check inflection for %q: %w", u.Surface, err)
			}
			if conflict {
				return Invalid(path, "the reading %q of %q matches a different inflected word. Look up the full written and spoken forms and verify the lemma in context", actual, u.Surface)
			}
			continue
		}
		if foldKana(actual) != foldKana(expected) {
			return Invalid(path, "the selected sense of %q has the attested reading %q, got %q. Check the quote, sense and pronunciation together", u.Surface, expected, actual)
		}
	}
	cursor, offset := 0, 0
	for _, run := range kanjiRun.FindAllStringIndex(line.Text, -1) {
		lo, hi := run[0], run[1]
		surface := line.Text[lo:hi]
		offset += len(utf16.Encode([]rune(line.Text[cursor:lo])))
		use := wire.Usage{Start: offset, End: offset + len(utf16.Encode([]rune(surface))), Surface: surface}
		cursor, offset = hi, use.End
		if utf8.RuneCountInString(surface) < 2 {
			continue
		}
		actual := line.ReadingFor(use)
		if actual == "" {
			continue
		}
		_, width := utf8.DecodeRuneInString(line.Text[hi:])
		expected, err := lexicon.WrittenReading(ctx, db, surface, line.Text[hi:hi+width])
		if err != nil {
			return fmt.Errorf("check reading for %q: %w", surface, err)
		}
		if expected != "" && foldKana(actual) != foldKana(expected) {
			return Invalid(path, "check %q: the dictionary gives %q, the annotations give %q", surface, expected, actual)
		}
	}
	return nil
}
