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
const englishAuxiliary = `(?:am|is|are|was|were|has|have|had|do|does|did|can|will|would|could|may|might|must|should)(?:n[’']t)?`

var (
	finite     = regexp.MustCompile(`(?i) ` + englishAuxiliary + ` `)
	clauseLink = regexp.MustCompile(`(?i)(?:^| )(so that|as soon as|when|while|before|after|because|if|since|unless|until|although|once|whether|that|so|and|but|or) `)
	// Only split ambiguous connectors before an apparent subject and finite
	// predicate. A noun phrase ("after dinner") or degree adverb ("so much")
	// alone cannot support a detached clause.
	clauseSubject     = regexp.MustCompile(`(?i)^(?:i|you|we|they|he|she|it|there)(?:['’](?:m|re|s|ve|ll|d))? [a-z]`)
	nominalPredicate  = regexp.MustCompile(`(?i)^(?:a|an|the|our|my|your|their|his|her|this|that|these|those) (?:[a-z'-]+ ){1,3}(?:[a-z]+ed|` + englishAuxiliary + `)(?: |$)`)
	nominalComplement = regexp.MustCompile(`(?i)^(?:it|this|that|he|she|they|we|you|i) (?:is|are|was|were|am) ((?:a|an|the) .+)$`)
	actionStart       = regexp.MustCompile(`(?i)(?:^(?:(?:could|can|would|will|may|shall|should|do|did) (?:i|we|you|they|he|she) |(?:i|we|you|they|he|she)(?:['’](?:d|ll)| (?:can|could|would|will|should|must)) )| (?:and|or|to) )`)
)

func englishBoundaries(text string, add func(string)) {
	text = strings.TrimSpace(text)
	// Test the dependent clause before splitting the main predicate. A
	// later auxiliary may belong to the subordinate subject, not the matrix.
	for _, loc := range clauseLink.FindAllStringSubmatchIndex(text, 4) {
		marker := strings.ToLower(text[loc[2]:loc[3]])
		body := strings.TrimSuffix(text[loc[1]:], "?")
		finiteBody := clauseSubject.MatchString(body) || nominalPredicate.MatchString(body)
		switch marker {
		case "so", "so that", "that", "whether", "and", "or", "but":
			if !finiteBody {
				continue
			}
		}
		if loc[0] > 0 {
			add(text[:loc[0]])
		}
		add(text[loc[2]:])
		if !finiteBody {
			continue
		}
		add(body)
		if noun := nominalComplement.FindStringSubmatch(body); noun != nil {
			add(noun[1])
		}
		if loc[0] == 0 {
			return
		}
		text = text[:loc[0]]
		break
	}
	if loc := finite.FindStringIndex(text); loc != nil {
		add(text[:loc[0]])
		if !strings.HasSuffix(text, "?") {
			add(text[loc[0]+1:])
		}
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
