package generator

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Propose both sides of subordinate clauses, and the predicate under
// polite requests and coordinated actions. These are competing hypotheses;
// grammar, reuse and meanings must still be checked in context.
var (
	finite      = regexp.MustCompile(`(?i) (?:am|is|are|was|were|has|have|had|do|does|did|can|will|would|could|may|might|must|should)(?:n[’']t)? `)
	subordinate = regexp.MustCompile(`(?i) (when|while|before|after|because|if|since|unless|until|although|once|as soon as) `)
	actionStart = regexp.MustCompile(`(?i)(?:^(?:(?:could|can|would|will|may|shall|should|do|did) (?:i|we|you|they|he|she) |(?:i|we|you|they|he|she)(?:['’](?:d|ll)| (?:can|could|would|will|should|must)) )| (?:and|or|to) )`)
)

func englishBoundaries(text string, add func(string)) {
	text = strings.TrimSpace(text)
	// A finite auxiliary can separate a multiword subject (including
	// nominalized actions) from its complete predicate.
	if loc := finite.FindStringIndex(text); loc != nil {
		add(text[:loc[0]])
		if !strings.HasSuffix(text, "?") {
			add(text[loc[0]+1:])
		}
	}
	for _, loc := range subordinate.FindAllStringIndex(text, 3) {
		add(text[:loc[0]])
		add(text[loc[0]+1:])
	}
	for _, loc := range actionStart.FindAllStringIndex(text, 4) {
		action := strings.TrimRight(text[loc[1]:], "?")
		if strings.Contains(action, " ") {
			add(action)
			// A movable sequencing adverb need not be part of the action.
			if k := strings.LastIndexByte(action, ' '); k >= 0 {
				stem, last := action[:k], action[k+1:]
				switch strings.ToLower(last) {
				case "first", "next", "later", "again", "please", "then", "now", "instead":
					add(strings.TrimSuffix(stem, ","))
				}
			}
		}
	}
}

// These are source offsets suggested by punctuation, not inferred translations.
// Only independent proposal and verification can turn a boundary into a card.
func clauseBoundaries(text, lang string) []string {
	var out []string
	start := 0
	emit := func(end int) {
		sentence := strings.TrimSpace(text[start:end])
		start = end
		add := func(part string) {
			part = strings.TrimSpace(part)
			if part != "" && !slices.Contains(out, part) {
				out = append(out, part)
			}
		}
		add(sentence)
		// Split internal syntax only inside its own clause. Expanding
		// across a comma often joins half of two unrelated clauses.
		if lang == "en" {
			for _, clause := range strings.FieldsFunc(sentence, func(r rune) bool { return r == ',' || r == ';' }) {
				englishBoundaries(clause, add)
			}
		}
		for i, r := range sentence {
			if r == ',' || r == '、' || r == ';' {
				tail := sentence[i+utf8.RuneLen(r):]
				add(tail)
				add(sentence[:i])
			}
		}
	}
	for i, r := range text {
		if !strings.ContainsRune(".!?。！？", r) {
			continue
		}
		end := i + utf8.RuneLen(r)
		if r == '.' && end < len(text) && text[end] != ' ' {
			continue
		}
		if lang == "en" && r == '?' {
			emit(end)
		} else {
			emit(i)
			start = end
		}
	}
	emit(len(text))
	return out
}
