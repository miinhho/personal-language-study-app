package wire

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"
)

const AlignedVersion = 2

// Nil denotes an older line. [] explicitly certifies a line with no annotations.
type Rubies []Ruby

type Ruby struct {
	Start int    `json:"start"`
	End   int    `json:"end"`
	Kana  string `json:"kana"`
}

func (r *Rubies) UnmarshalJSON(data []byte) error {
	var raw []struct {
		Start *int   `json:"start"`
		End   int    `json:"end"`
		Kana  string `json:"kana"`
	}
	if err := json.Unmarshal(data, &raw, json.RejectUnknownMembers(true)); err != nil {
		return err
	}
	if raw == nil {
		return errors.New("ruby must be an array")
	}
	spans := make(Rubies, len(raw))
	for i, entry := range raw {
		if entry.Start == nil {
			return fmt.Errorf("ruby[%d] missing start", i)
		}
		spans[i] = Ruby{*entry.Start, entry.End, entry.Kana}
	}
	*r = spans
	return nil
}

func (p Practice) Version() int {
	for _, line := range p.Lines {
		if line.Ruby != nil {
			return AlignedVersion
		}
	}
	return Version
}

func rubyBase(c rune) bool {
	return unicode.Is(unicode.Han, c) || strings.ContainsRune("々〇%％℃¥￥", c) ||
		c >= '0' && c <= '9' || c >= '０' && c <= '９' ||
		c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' ||
		c >= 'Ａ' && c <= 'Ｚ' || c >= 'ａ' && c <= 'ｚ'
}

func validLabel(s string) bool {
	sound := false
	for _, c := range s {
		if c >= 'ぁ' && c <= 'ゖ' {
			sound = true
		} else if c != 'ー' {
			return false
		}
	}
	return sound
}

// ReadingFor is used only on validated cards. No card can cut a ruby span.
func (l Line) ReadingFor(u Usage) string {
	if l.Ruby == nil {
		return ""
	}
	units := utf16.Encode([]rune(u.Surface))
	var out strings.Builder
	from := 0
	first := sort.Search(len(l.Ruby), func(i int) bool { return l.Ruby[i].End > u.Start })
	for _, r := range l.Ruby[first:] {
		if r.Start >= u.End {
			break
		}
		lo, hi := r.Start-u.Start, r.End-u.Start
		if lo < from || hi > len(units) || hi <= lo {
			return ""
		}
		out.WriteString(string(utf16.Decode(units[from:lo])))
		out.WriteString(r.Kana)
		from = hi
	}
	out.WriteString(string(utf16.Decode(units[from:])))
	return out.String()
}

// AlignedReading projects one authoritative sequence of sounds. The same
// boundaries must work for every card, including overlapping phrases.
func (l Line) AlignedReading() (string, error) {
	boundaries := map[int]bool{}
	for _, cards := range [][]Usage{l.Uses, l.Chunks} {
		for _, u := range cards {
			boundaries[u.Start], boundaries[u.End] = true, true
		}
	}
	var out strings.Builder
	offset, i := 0, 0
	inside := false
	for _, c := range l.Text {
		next := offset + utf16.RuneLen(c)
		if inside || i < len(l.Ruby) && l.Ruby[i].Start == offset {
			r := l.Ruby[i]
			if !rubyBase(c) || r.End < next {
				return "", fmt.Errorf("invalid ruby[%d] at UTF-16 offset %d", i, offset)
			}
			if offset == r.Start {
				if !validLabel(r.Kana) {
					return "", fmt.Errorf("ruby[%d] needs a hiragana reading", i)
				}
				out.WriteString(r.Kana)
			} else if boundaries[offset] {
				return "", fmt.Errorf("split ruby[%d] at the card boundary (UTF-16 offset %d)", i, offset)
			}
			inside = next < r.End
			if !inside {
				i++
			}
		} else {
			if rubyBase(c) {
				return "", fmt.Errorf("missing annotation for %q at UTF-16 offset %d", c, offset)
			}
			out.WriteRune(c)
		}
		offset = next
	}
	if i != len(l.Ruby) {
		return "", errors.New("ruby outside the original text")
	}
	if !strings.ContainsFunc(out.String(), func(r rune) bool { return unicode.In(r, unicode.Hiragana, unicode.Katakana) }) {
		return "", errors.New("Japanese reading must contain kana")
	}
	return out.String(), nil
}
