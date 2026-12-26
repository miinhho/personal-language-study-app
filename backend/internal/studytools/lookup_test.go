package studytools

import (
	"database/sql"
	"fmt"
	"os"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

func TestLookupAlternatesAndPaging(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE senses(id TEXT PRIMARY KEY,lang,lemma,gloss,reading);
		CREATE TABLE forms(lemma,sense);
		INSERT INTO senses VALUES
			('a','en','take off','leave',''),
			('z','en','took off','exact',''),
			('b','ja','急ぐ','hurry','いそぐ');
		INSERT INTO forms VALUES ('took off','a'),('took off','a'),('急いで','b');`)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	hits, err := Search(ctx, db, Lookup{Lang: "en", Lemma: " Took  OFF "})
	if err != nil || len(hits) != 2 || hits[0].ID != "z" || hits[1].ID != "a" {
		t.Fatalf("canonical priority and deduplication: %v %v", hits, err)
	}
	hits, err = Search(ctx, db, Lookup{Lang: "ja", Lemma: "急いで"})
	if err != nil || len(hits) != 1 || hits[0].Lemma != "急ぐ" {
		t.Fatalf("Japanese form: %v %v", hits, err)
	}
	for _, query := range []string{"b", "急いで", "take", "took off today", "take%"} {
		hits, err := Search(ctx, db, Lookup{Lang: "en", Lemma: query})
		if err != nil || len(hits) != 0 {
			t.Fatalf("unexpected match for %q: %v %v", query, hits, err)
		}
	}
	for i := range 57 {
		if _, err := db.Exec("INSERT INTO senses VALUES(?,'en','run','meaning','')", fmt.Sprintf("r%02d", i)); err != nil {
			t.Fatal(err)
		}
	}
	for offset, want := range map[int]int{0: 50, 50: 7, 57: 0} {
		hits, err := Search(ctx, db, Lookup{Lang: "en", Lemma: "run", Offset: offset})
		if err != nil || len(hits) != want {
			t.Fatalf("offset %d: %v %v", offset, hits, err)
		}
		for i, hit := range hits {
			if hit.ID != fmt.Sprintf("r%02d", i+offset) {
				t.Fatalf("unstable page order at %d: %s", i+offset, hit.ID)
			}
		}
	}
	if _, err := Search(ctx, db, Lookup{Lang: "en", Lemma: "run", Offset: -1}); err == nil {
		t.Fatal("accepted a negative offset")
	}
}

func TestJapaneseSpellingBeforeGeneratedAliases(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE senses(id TEXT PRIMARY KEY,lang,lemma,gloss,reading);
		CREATE TABLE forms(lemma,reading,sense,ordinal);
		INSERT INTO senses VALUES
		('a','ja','住む','live','すむ'),
		('b','ja','やる','do','やる'),
		('c','ja','行く','other sense','いく'),
		('z','ja','行く','go','いく'),
		('y','ja','済みません','excuse me','すみません');
		INSERT INTO forms VALUES
		('すみません','','a',0),('行った','','b',0),
		('行った','','c',0),('行った','','z',0),('すみません','','y',0),
		('住む','すむ','a',1),('やる','やる','b',1),
		('行く','いく','c',2),('行く','いく','z',1),('済みません','すみません','y',1);`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		surface string
		first   string
		count   int
	}{{"すみません", "y", 2}, {"行った", "z", 3}} {
		hits, err := Search(t.Context(), db, Lookup{Lang: "ja", Lemma: tc.surface})
		if err != nil || len(hits) != tc.count || hits[0].ID != tc.first {
			t.Errorf("%q: %v %v", tc.surface, hits, err)
		}
	}
}

func TestPipelineLookup(t *testing.T) {
	path := os.Getenv("STUDY_LOOKUP_DB")
	if path == "" {
		t.Skip("set STUDY_LOOKUP_DB to a freshly built pipeline database")
	}
	ctx := t.Context()
	db, err := database.OpenLexicon(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, tc := range []struct{ lang, surface, lemma string }{
		{"en", "Took off", "take off"}, {"en", "checking in", "check in"},
		{"en", "putting off", "put off"}, {"en", "carried on", "carry on"},
		{"en", "made it", "make it"}, {"ja", "急いで", "急ぐ"},
		{"ja", "乗り換えた", "乗り換える"}, {"ja", "取り消しました", "取り消す"},
		{"ja", "予約しました", "予約"}, {"ja", "間に合わなかった", "間に合う"},
		{"ja", "いそぐ", "急ぐ"}, {"ja", "行って", "行く"},
	} {
		t.Run(tc.surface, func(t *testing.T) {
			hits, err := Search(ctx, db, Lookup{Lang: tc.lang, Lemma: tc.surface})
			if err != nil {
				t.Fatal(err)
			}
			for _, hit := range hits {
				if hit.Lemma == tc.lemma {
					if ok, err := database.ValidSurface(ctx, db, tc.lang, hit.ID, hit.Lemma, tc.surface); err != nil || !ok {
						t.Fatalf("lookup form failed validation: %v", err)
					}
					exact, err := Search(ctx, db, Lookup{Lang: tc.lang, Lemma: hit.ID})
					if err != nil || len(exact) != 1 || exact[0] != hit {
						t.Fatalf("lost sense identity: %v %v", exact, err)
					}
					return
				}
			}
			t.Fatalf("missing %s in %d senses", tc.lemma, len(hits))
		})
	}
}
