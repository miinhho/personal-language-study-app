package generator

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

type spanCandidate struct {
	Line  int        `json:"line"`
	Usage wire.Usage `json:"usage"`
	Gloss string     `json:"gloss"`
	POS   string     `json:"pos"`
}

type spanTerm struct {
	line, start, end int
	surface, term    string
	weight           int
}

type spanSense struct {
	id, lemma, gloss, pos string
}

var englishSpanWord = regexp.MustCompile(`[\pL\pN]+(?:['’‐‑-][\pL\pN]+)*`)

// spanCandidates finds exact dictionary forms for additional annotations. The
// caller chooses senses in context. Search is bounded to eight lines and
// indexed lookups of the generated terms. Ambiguous terms are offered with
// their complete set of distinct content senses, or omitted when too broad.
func spanCandidates(ctx context.Context, lex *sql.DB, p wire.Practice) ([]spanCandidate, error) {
	if p.Lang != "en" && p.Lang != "ja" {
		return nil, fmt.Errorf("unsupported language %q", p.Lang)
	}
	var spans []spanTerm
	terms := make(map[string]bool)
	for line, l := range p.Lines[:min(len(p.Lines), 8)] {
		add := func(start, end, weight int, surface string) {
			for _, u := range l.Uses {
				if start < u.End && u.Start < end {
					return
				}
			}
			term := strings.Join(strings.Fields(surface), " ")
			if p.Lang == "en" {
				term = strings.ToLower(term)
			}
			if term == "" || (!terms[term] && len(terms) >= 3200) {
				return
			}
			terms[term] = true
			spans = append(spans, spanTerm{line, start, end, surface, term, weight})
		}
		// Limit work on unexpectedly long input.
		runes := []rune(l.Text)
		if len(runes) > 200 {
			continue
		}
		if p.Lang == "en" {
			words := englishSpanWord.FindAllStringIndex(l.Text, -1)
			for i, word := range words {
				for n := 1; n <= 8 && i+n <= len(words); n++ {
					begin, end := word[0], words[i+n-1][1]
					surface := l.Text[begin:end]
					if n > 1 && strings.TrimSpace(l.Text[words[i+n-2][1]:words[i+n-1][0]]) != "" {
						break
					}
					if n > 1 && len(strings.Fields(surface)) != n {
						continue
					}
					startUnit := len(utf16.Encode([]rune(l.Text[:begin])))
					endUnit := startUnit + len(utf16.Encode([]rune(surface)))
					if englishUsageBoundary(l.Text, startUnit, endUnit) {
						add(startUnit, endUnit, n, surface)
					}
				}
			}
		} else {
			units := make([]int, len(runes)+1)
			for i, r := range runes {
				units[i+1] = units[i] + utf16.RuneLen(r)
			}
			for i := range runes {
				if !japaneseSpanStart(runes, i) {
					continue
				}
				for n := 2; n <= 24 && i+n <= len(runes); n++ {
					end := i + n
					if !japaneseSpanEnd(runes, end) {
						continue
					}
					surface := string(runes[i:end])
					if strings.ContainsFunc(surface, func(r rune) bool {
						return !(unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) ||
							unicode.Is(unicode.Katakana, r) || strings.ContainsRune("ー々ヶ", r))
					}) {
						continue
					}
					add(units[i], units[end], n, surface)
				}
			}
		}
	}
	if len(terms) == 0 {
		return nil, nil
	}
	keys := make([]string, 0, len(terms))
	for term := range terms {
		keys = append(keys, term)
	}
	slices.Sort(keys)
	hits, err := spanDictionaryHits(ctx, lex, p.Lang, keys)
	if err != nil {
		return nil, err
	}
	eligible := spans[:0]
	for _, span := range spans {
		// The reviewer identifies an option by its line and literal quote.
		// Never ask it to infer which occurrence the offset points to.
		if len(hits[span.term]) != 0 && strings.Count(p.Lines[span.line].Text, span.surface) == 1 {
			eligible = append(eligible, span)
		}
	}
	// Prefer dictionary expressions and learner turns before isolated words.
	slices.SortFunc(eligible, func(a, b spanTerm) int {
		if n := cmp.Compare(spanPhraseRank(p.Lang, hits[b.term]), spanPhraseRank(p.Lang, hits[a.term])); n != 0 {
			return n
		}
		if p.Lines[a.line].Mine != p.Lines[b.line].Mine {
			if p.Lines[a.line].Mine {
				return -1
			}
			return 1
		}
		if n := cmp.Compare(b.weight, a.weight); n != 0 {
			return n
		}
		if n := cmp.Compare(len(hits[a.term]), len(hits[b.term])); n != 0 {
			return n
		}
		if n := cmp.Compare(a.line, b.line); n != 0 {
			return n
		}
		if n := cmp.Compare(a.start, b.start); n != 0 {
			return n
		}
		return cmp.Compare(b.end, a.end)
	})
	var selected []spanTerm
	var perLine [8]int
	alternatives := 0
	// First distribute candidates across turns, then allow a second per turn.
	for cap := 1; cap <= 2 && len(selected) < 8; cap++ {
		for _, span := range eligible {
			if len(selected) == 8 {
				break
			}
			if alternatives+len(hits[span.term]) > 20 || perLine[span.line] >= cap || slices.ContainsFunc(selected, func(s spanTerm) bool {
				if s.line == span.line && span.start < s.end && s.start < span.end {
					return true
				}
				return slices.ContainsFunc(hits[s.term], func(a spanSense) bool {
					return slices.ContainsFunc(hits[span.term], func(b spanSense) bool {
						return a.lemma == b.lemma
					})
				})
			}) {
				continue
			}
			selected = append(selected, span)
			perLine[span.line]++
			alternatives += len(hits[span.term])
		}
	}
	var result []spanCandidate
	for _, span := range selected {
		for _, hit := range hits[span.term] {
			result = append(result, spanCandidate{span.line, wire.Usage{
				Start: span.start, End: span.end, Surface: span.surface, Lemma: hit.lemma, Sense: hit.id,
			}, hit.gloss, hit.pos})
		}
	}
	return result, nil
}

// Japanese expressions often contain an internal particle. English
// multiword headwords include phrasal verbs and fixed expressions.
func spanPhraseRank(lang string, hits []spanSense) int {
	for _, hit := range hits {
		if lang == "en" && strings.Contains(hit.lemma, " ") {
			return 1
		}
		if lang == "ja" {
			r := []rune(hit.lemma)
			for i := 1; i+1 < len(r); i++ {
				if strings.ContainsRune("をにがとへで", r[i]) {
					return 1
				}
			}
		}
	}
	return 0
}

func japaneseSpanStart(r []rune, i int) bool {
	if i == 0 {
		return true
	}
	prev := r[i-1]
	if unicode.Is(unicode.Hiragana, prev) {
		return strings.ContainsRune("はがをにへでとものやかねよ", prev)
	}
	// Never start inside a written compound, even when its suffix is
	// independently a dictionary word.
	return !unicode.IsLetter(prev) && !unicode.IsNumber(prev)
}

func japaneseSpanEnd(r []rune, end int) bool {
	if end == len(r) {
		return true
	}
	next := r[end]
	if unicode.Is(unicode.Han, next) && unicode.Is(unicode.Hiragana, r[end-1]) {
		return true
	}
	return unicode.Is(unicode.Hiragana, next) || (!unicode.IsLetter(next) && !unicode.IsNumber(next))
}

// Query exact headwords and registered forms in batches. CROSS JOIN keeps
// SQLite looking up each term through the lemma and forms indexes.
func spanDictionaryHits(ctx context.Context, lex *sql.DB, lang string, terms []string) (map[string][]spanSense, error) {
	var hints bool
	if err := lex.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='usage_hints' AND type='table')").Scan(&hints); err != nil {
		return nil, err
	}
	result := make(map[string][]spanSense)
	for len(terms) > 0 {
		n := min(400, len(terms))
		args := make([]any, 0, n+1)
		for _, term := range terms[:n] {
			args = append(args, term)
		}
		args = append(args, lang)
		hintSQL, join := "''", ""
		if hints {
			hintSQL = "coalesce(h.part_of_speech,'')"
			join = " LEFT JOIN usage_hints h ON h.sense=s.id"
		}
		query := `WITH terms(term) AS (VALUES ` + strings.TrimSuffix(strings.Repeat("(?),", n), ",") + `),
		    matches AS (
		      SELECT t.term,s.id,0 priority FROM terms t CROSS JOIN senses s ON s.lemma=t.term WHERE s.lang=?` + fmt.Sprint(n+1) + `
		      UNION ALL
		      SELECT t.term,s.id,1 priority FROM terms t CROSS JOIN forms f ON f.lemma=t.term
		      CROSS JOIN senses s ON s.id=f.sense WHERE s.lang=?` + fmt.Sprint(n+1)
		query += `), unique_hits AS (
		      SELECT term,id,min(priority) priority FROM matches GROUP BY term,id
		    ), details AS (
		      SELECT m.term,s.id,s.lemma,s.gloss,` + hintSQL + ` pos
		      FROM unique_hits m CROSS JOIN senses s ON s.id=m.id` + join + `
		    ), distinct_senses AS (
		      SELECT term,min(id) id,lemma,gloss,pos FROM details GROUP BY term,lemma,gloss,pos
		    ), ranked AS (
		      SELECT *,count(*) OVER (PARTITION BY term) total FROM distinct_senses
		    ) SELECT term,id,lemma,gloss,pos FROM ranked WHERE total<=16 ORDER BY term,id`
		rows, err := lex.QueryContext(ctx, query, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var term string
			var s spanSense
			if err := rows.Scan(&term, &s.id, &s.lemma, &s.gloss, &s.pos); err != nil {
				rows.Close()
				return nil, err
			}
			if s.id == "" || s.lemma == "" || s.gloss == "" || utf8.RuneCountInString(s.gloss) > 300 || !contentPOS(s.pos) {
				continue
			}
			result[term] = append(result[term], s)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		terms = terms[n:]
	}
	// Offer every distinct content sense for a term or none of them. Picking
	// the first few IDs would silently hide the correct contextual sense.
	for term, hits := range result {
		if len(hits) > 8 {
			delete(result, term)
		}
	}
	return result, nil
}

func contentPOS(pos string) bool {
	p := strings.ToLower(pos)
	for _, excluded := range []string{"particle", "auxiliary", "pronoun", "preposition", "determiner", "article", "conjunction", "prefix", "suffix"} {
		if strings.Contains(p, excluded) {
			return false
		}
	}
	return true
}
