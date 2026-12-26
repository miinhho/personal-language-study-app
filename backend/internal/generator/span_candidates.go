package generator

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

type spanCandidate struct {
	Line     int        `json:"line"`
	Usage    wire.Usage `json:"usage"`
	Gloss    string     `json:"gloss"`
	POS      string     `json:"pos"`
	Referent string     `json:"referent,omitempty"`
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
			if p.Lang == "en" && utf8.RuneCountInString(surface) == 1 {
				return
			}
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
			starts, err := japaneseSupportedStarts(ctx, lex, runes)
			if err != nil {
				return nil, err
			}
			for i := range runes {
				if !japaneseSpanStart(runes, i) && !starts[i] {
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
		if len(hits[span.term]) != 0 && spanHasPlausibleSpelling(p.Lang, span.surface, hits[span.term]) &&
			strings.Count(p.Lines[span.line].Text, span.surface) == 1 {
			eligible = append(eligible, span)
		}
	}
	// Prefer learner turns and dictionary expressions. For equally useful
	// options, favor fewer senses so more distinct words fit in the review.
	slices.SortFunc(eligible, func(a, b spanTerm) int {
		if p.Lines[a.line].Mine != p.Lines[b.line].Mine {
			if p.Lines[a.line].Mine {
				return -1
			}
			return 1
		}
		if n := cmp.Compare(spanPhraseRank(p.Lang, hits[b.term]), spanPhraseRank(p.Lang, hits[a.term])); n != 0 {
			return n
		}
		if n := cmp.Compare(spanWordRank(p.Lang, b.surface), spanWordRank(p.Lang, a.surface)); n != 0 {
			return n
		}
		if n := cmp.Compare(len(hits[a.term]), len(hits[b.term])); n != 0 {
			return n
		}
		if n := cmp.Compare(b.weight, a.weight); n != 0 {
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
	clipped := make(map[[3]int]bool)
	alternatives := 0
	// Distribute options across learner turns before spending the remaining
	// budget on partner turns. Four spans per learner turn allow ordinary
	// content words to survive alongside a useful dictionary expression.
	for _, mine := range []bool{true, false} {
		limit := 4
		if !mine {
			limit = 2
		}
		for cap := 1; cap <= limit && len(selected) < 16; cap++ {
			for _, span := range eligible {
				if len(selected) == 16 {
					break
				}
				if p.Lines[span.line].Mine != mine || alternatives+len(hits[span.term]) > 40 || perLine[span.line] >= cap || slices.ContainsFunc(selected, func(s spanTerm) bool {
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
				if p.Lang == "ja" {
					key := [3]int{span.line, span.start, span.end}
					if _, ok := clipped[key]; !ok {
						units := utf16.Encode([]rune(p.Lines[span.line].Text))
						following := string(utf16.Decode(units[span.end:]))
						cut, err := database.JapaneseVerbContinuation(ctx, lex, span.surface, following)
						if err != nil {
							return nil, fmt.Errorf("check Japanese candidate boundary: %w", err)
						}
						clipped[key] = cut
					}
					if clipped[key] {
						continue
					}
				}
				selected = append(selected, span)
				perLine[span.line]++
				alternatives += len(hits[span.term])
			}
		}
	}
	var result []spanCandidate
	for _, span := range selected {
		for _, hit := range hits[span.term] {
			result = append(result, spanCandidate{span.line, wire.Usage{
				Start: span.start, End: span.end, Surface: span.surface, Lemma: hit.lemma, Sense: hit.id,
			}, hit.gloss, hit.pos, ""})
		}
	}
	return result, nil
}

// Japanese has no spaces. Admit a new start after a conjugated predicate,
// adverb or auxiliary only when the preceding spelling has dictionary
// evidence. A particle such as から also needs a preceding predicate. This
// avoids opening every kana boundary inside a compound or inflection.
func japaneseSupportedStarts(ctx context.Context, lex *sql.DB, r []rune) (map[int]bool, error) {
	var hasHints bool
	if err := lex.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='usage_hints')").Scan(&hasHints); err != nil {
		return nil, err
	}
	out := make(map[int]bool)
	if !hasHints {
		return out, nil
	}
	type contextSpan struct {
		end  int
		term string
	}
	var spans []contextSpan
	terms := make(map[string]bool)
	add := func(end int, term string) {
		if utf8.RuneCountInString(term) < 2 {
			return
		}
		if !terms[term] && len(terms) >= 3200 {
			return
		}
		terms[term] = true
		spans = append(spans, contextSpan{end, term})
	}
	for i := 1; i < len(r); i++ {
		if japaneseSpanStart(r, i) || !unicode.Is(unicode.Hiragana, r[i-1]) {
			continue
		}
		// Kana starts are especially ambiguous. The common te/de connection
		// can precede a kana adjective; other new starts must be written
		// with kanji or katakana.
		if !unicode.Is(unicode.Han, r[i]) && !unicode.Is(unicode.Katakana, r[i]) &&
			!(unicode.Is(unicode.Hiragana, r[i]) && strings.ContainsRune("てで", r[i-1])) {
			continue
		}
		for j := i - 1; j >= max(0, i-16); j-- {
			if !japaneseSpanStart(r, j) && !(j > 0 && strings.ContainsRune("てで", r[j-1])) {
				continue
			}
			term := string(r[j:i])
			if strings.ContainsFunc(term, func(c rune) bool {
				return !(unicode.Is(unicode.Han, c) || unicode.Is(unicode.Hiragana, c) || unicode.Is(unicode.Katakana, c) || c == 'ー')
			}) {
				continue
			}
			add(i, term)
		}
		for _, particle := range []string{"から", "ので", "のに", "けど", "なら"} {
			pr := []rune(particle)
			if i <= len(pr) || string(r[i-len(pr):i]) != particle {
				continue
			}
			end := i - len(pr)
			for j := end - 1; j >= max(0, end-16); j-- {
				if !japaneseSpanStart(r, j) && !(j > 0 && strings.ContainsRune("てで", r[j-1])) {
					continue
				}
				term := string(r[j:end])
				if !strings.ContainsFunc(term, func(c rune) bool {
					return !(unicode.Is(unicode.Han, c) || unicode.Is(unicode.Hiragana, c) || unicode.Is(unicode.Katakana, c) || c == 'ー')
				}) {
					add(i, term)
				}
			}
		}
	}
	keys := make([]string, 0, len(terms))
	for term := range terms {
		keys = append(keys, term)
	}
	slices.Sort(keys)
	supported := make(map[string]bool)
	for len(keys) > 0 {
		n := min(400, len(keys))
		data, err := json.Marshal(keys[:n])
		if err != nil {
			return nil, err
		}
		rows, err := lex.QueryContext(ctx, `WITH terms AS (SELECT value term FROM json_each(?)),
			matches AS (
			 SELECT t.term,s.id FROM terms t CROSS JOIN senses s ON s.lemma=t.term WHERE s.lang='ja'
			 UNION SELECT t.term,f.sense FROM terms t CROSS JOIN forms f ON f.lemma=t.term
			)
			SELECT m.term,s.lemma,coalesce(h.part_of_speech,'') FROM matches m
			CROSS JOIN senses s ON s.id=m.id CROSS JOIN usage_hints h ON h.sense=s.id WHERE s.lang='ja'`, string(data))
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var term, lemma, pos string
			if err := rows.Scan(&term, &lemma, &pos); err != nil {
				rows.Close()
				return nil, err
			}
			pos = strings.ToLower(pos)
			primary := strings.SplitN(pos, ",", 2)[0]
			if strings.Contains(primary, "verb") || strings.Contains(primary, "adjective") ||
				strings.Contains(primary, "adverb") || strings.Contains(primary, "auxiliary") ||
				(strings.Contains(pos, "suru") && term != lemma && strings.HasPrefix(term, lemma)) {
				supported[term] = true
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		keys = keys[n:]
	}
	for _, span := range spans {
		if supported[span.term] {
			out[span.end] = true
		}
	}
	return out, nil
}

// Short kana strings can match readings of unrelated kanji words across
// grammatical boundaries. Keep longer kana spellings and explicit headwords.
func spanHasPlausibleSpelling(lang, surface string, hits []spanSense) bool {
	if lang != "ja" || utf8.RuneCountInString(surface) > 3 {
		return true
	}
	for _, r := range surface {
		if !unicode.Is(unicode.Hiragana, r) {
			return true
		}
	}
	for _, hit := range hits {
		if hit.lemma == surface {
			return true
		}
	}
	return false
}

// Short function-like forms are often dictionary headwords with unrelated
// senses. Prefer substantive forms when the review budget is limited.
func spanWordRank(lang, surface string) int {
	if lang == "en" {
		if utf8.RuneCountInString(surface) >= 3 {
			return 1
		}
		return 0
	}
	if utf8.RuneCountInString(surface) >= 3 || strings.ContainsFunc(surface, func(r rune) bool {
		return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Katakana, r)
	}) {
		return 1
	}
	return 0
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
		    ) SELECT term,id,lemma,gloss,pos FROM ranked WHERE total<=64 ORDER BY term,id`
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
		if len(hits) > 12 {
			delete(result, term)
		}
	}
	return result, nil
}

func contentPOS(pos string) bool {
	// A noun can have a later description such as "nouns which may take
	// the genitive case particle". Only the primary POS is a category.
	p := strings.ToLower(strings.SplitN(pos, ",", 2)[0])
	for _, excluded := range []string{"particle", "auxiliary", "pronoun", "preposition", "determiner", "article", "conjunction", "prefix", "suffix", "interjection"} {
		if strings.Contains(p, excluded) {
			return false
		}
	}
	return true
}
