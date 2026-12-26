package generator

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestSpanContentAndSpelling(t *testing.T) {
	if !contentPOS("noun (common), nouns which may take the genitive case particle 'no'") ||
		contentPOS("particle, sentence ending particle") || contentPOS("interjection") {
		t.Fatal("incorrect primary POS classification")
	}
	if spanHasPlausibleSpelling("ja", "はどう", []spanSense{{lemma: "波動"}}) ||
		!spanHasPlausibleSpelling("ja", "うれしい", []spanSense{{lemma: "嬉しい"}}) ||
		!spanHasPlausibleSpelling("ja", "また", []spanSense{{lemma: "また"}}) {
		t.Fatal("incorrect kana spelling filter")
	}
}

func TestSpanCandidatesExactFormsAndAmbiguity(t *testing.T) {
	lex, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "lex.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer lex.Close()
	if _, err := lex.Exec(`CREATE TABLE senses(id TEXT PRIMARY KEY,lang TEXT,lemma TEXT,gloss TEXT);
	    CREATE INDEX by_lemma ON senses(lang,lemma);
	    CREATE TABLE forms(lemma TEXT,sense TEXT);
	    CREATE INDEX by_form ON forms(lemma);
	    CREATE TABLE usage_hints(sense TEXT PRIMARY KEY,part_of_speech TEXT);
	    INSERT INTO senses VALUES
	      ('phrase','en','look after','take care of'),('look','en','look','direct the eyes'),
	      ('cat','en','cat','a feline'),('the','en','the','article'),
	      ('ja','ja','預かる','to look after'),('ja2','ja','待つ','to wait'),
	      ('catch1','en','catch','one'),('catch2','en','catch','two'),('catch3','en','catch','three'),
	      ('catch4','en','catch','four'),('catch5','en','catch','five'),
	      ('catch6','en','catch','six'),('catch7','en','catch','seven'),
('catch8','en','catch','eight'),('catch9','en','catch','nine'),
('catch10','en','catch','ten'),('catch11','en','catch','eleven'),
('catch12','en','catch','twelve'),('catch13','en','catch','thirteen');
	    INSERT INTO forms VALUES('looked after','phrase'),('預かって','ja'),('待って','ja2');
	    INSERT INTO usage_hints VALUES
	      ('phrase','verb'),('look','verb'),('cat','noun'),('the','article'),
	      ('ja','transitive verb'),('ja2','verb');`); err != nil {
		t.Fatal(err)
	}
	p := wire.Practice{Lang: "en", Lines: []wire.Line{
		{Text: "😀 I looked after the cat.", Uses: []wire.Usage{{Start: 21, End: 24}}},
		{Text: "Catch the cat."},
	}}
	got, err := spanCandidates(t.Context(), lex, p)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Usage.Sense != "phrase" || got[0].Usage.Surface != "looked after" ||
		got[0].Usage.Start != 5 || got[0].Usage.End != 17 || got[1].Usage.Sense != "cat" {
		t.Fatalf("unexpected candidates: %+v", got)
	}
	p = wire.Practice{Lang: "en", Lines: []wire.Line{{Text: "The cat."}, {Mine: true, Text: "My cat."}, {Mine: true, Text: "A cat and a cat."}}}
	got, err = spanCandidates(t.Context(), lex, p)
	if err != nil || len(got) != 1 || got[0].Line != 1 {
		t.Fatalf("learner first, repeated and ambiguous occurrences omitted: %v %v", got, err)
	}
	if _, err := lex.Exec("DELETE FROM senses WHERE id='catch13'"); err != nil {
		t.Fatal(err)
	}
	senses, err := spanDictionaryHits(t.Context(), lex, "en", []string{"catch"})
	if err != nil || len(senses["catch"]) != 12 {
		t.Fatalf("all twelve distinct senses must be retained: %v %v", senses, err)
	}
	p = wire.Practice{Lang: "ja", Lines: []wire.Line{
		{Text: "😀私が預かっておく。"}, {Text: "ここで待って。"},
	}}
	got, err = spanCandidates(t.Context(), lex, p)
	if err != nil || len(got) != 2 || got[0].Usage.Sense != "ja" ||
		got[0].Usage.Start != 4 || got[0].Usage.End != 8 || got[1].Usage.Sense != "ja2" {
		t.Fatalf("Japanese candidates: %+v %v", got, err)
	}
	if _, err := lex.Exec(`INSERT INTO senses VALUES
		('g1','en','get into','enter'),('g2','en','get into','become involved'),
		('g3','en','get into','develop an interest'),('g4','en','get into','put on'),
		('g5','en','get into','gain admission'),('g6','en','get into','enter'),
		('long','en','take a closer look at','examine carefully'),
		('interest','ja','関心を持つ','to be interested in');
		INSERT INTO forms VALUES('関心を持って','interest');
		INSERT INTO usage_hints VALUES
		('g1','verb'),('g2','verb'),('g3','verb'),('g4','verb'),('g5','verb'),('g6','verb'),
		('long','verb'),('interest','expressions (phrases, clauses, etc.)');`); err != nil {
		t.Fatal(err)
	}
	got, err = spanCandidates(t.Context(), lex, wire.Practice{Lang: "en", Lines: []wire.Line{
		{Mine: true, Text: "Take a closer look at it."},
		{Mine: true, Text: "I get into trouble."},
	}})
	if err != nil || len(got) != 6 || got[0].Usage.Sense != "long" {
		t.Fatalf("long expression and all distinct senses: %+v %v", got, err)
	}
	got, err = spanCandidates(t.Context(), lex, wire.Practice{Lang: "ja", Lines: []wire.Line{
		{Mine: true, Text: "鳥に関心を持っている。"},
		{Text: "関心を持ってください。"},
	}})
	if err != nil || len(got) != 1 || got[0].Usage.Sense != "interest" || got[0].Line != 0 {
		t.Fatalf("Japanese expression and preferred occurrence: %+v %v", got, err)
	}
}

// Exercise the actual generated dialogues and read-only dictionary when provided.
func TestSpanCandidatesOnDialogueFile(t *testing.T) {
	path, fixture := os.Getenv("STUDY_LOOKUP_DB"), os.Getenv("STUDY_SPAN_FIXTURE")
	if path == "" || fixture == "" {
		t.Skip("STUDY_LOOKUP_DB and STUDY_SPAN_FIXTURE not set")
	}
	ctx := t.Context()
	lex, err := database.OpenLexicon(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer lex.Close()
	file, err := os.Open(fixture)
	if err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(file)
	defer file.Close()
	count := 0
	for scanner.Scan() {
		count++
		var p wire.Practice
		if err := json.Unmarshal(scanner.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		lang := p.Lang
		got, err := spanCandidates(ctx, lex, p)
		if err != nil || len(got) > 40 {
			t.Fatalf("%s %d: %+v %v", lang, count, got, err)
		}
		if os.Getenv("STUDY_SPAN_TRACE") != "" {
			for _, c := range got {
				t.Logf("%s %d line=%d surface=%q lemma=%q gloss=%q", lang, count, c.Line, c.Usage.Surface, c.Usage.Lemma, c.Gloss)
			}
		}
		if os.Getenv("STUDY_SPAN_JSON") != "" {
			data, err := json.Marshal(struct {
				ID         string          `json:"id"`
				Candidates []spanCandidate `json:"candidates"`
			}{p.ID, got})
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("SPAN_JSON %s", data)
		}
		again, err := spanCandidates(ctx, lex, p)
		if err != nil || !reflect.DeepEqual(got, again) {
			t.Fatalf("%s %d: unstable result", lang, count)
		}
		for _, c := range got {
			u := c.Usage
			units := utf16.Encode([]rune(p.Lines[c.Line].Text))
			if u.Start < 0 || u.End > len(units) || u.End <= u.Start ||
				string(utf16.Decode(units[u.Start:u.End])) != u.Surface || u.Meaning != "" {
				t.Fatalf("invalid span: %+v", c)
			}
			for _, old := range p.Lines[c.Line].Uses {
				if u.Start < old.End && old.Start < u.End {
					t.Fatalf("overlapping annotation: %+v", c)
				}
			}
			valid, err := database.ValidSurface(ctx, lex, lang, u.Sense, u.Lemma, u.Surface)
			if err != nil || !valid {
				t.Fatalf("unregistered candidate: %+v %v", c, err)
			}
			if strings.TrimSpace(c.Gloss) == "" {
				t.Fatalf("missing gloss: %+v", c)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if count == 0 {
		t.Fatal("empty dialogue fixture")
	}
}
