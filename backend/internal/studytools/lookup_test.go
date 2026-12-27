package studytools

import (
	"fmt"
	"os"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
	"github.com/miinhho/personal-language-study-app/backend/internal/lexicon"
)

func TestLookupAlternatesAndPaging(t *testing.T) {
	db := lessontest.NewLexicon(t, ":memory:")
	_, err := db.Exec(`INSERT INTO senses VALUES
			('a','en','take off','leave',''),
			('z','en','took off','exact',''),
			('b','ja','急ぐ','hurry','いそぐ');
		INSERT INTO forms VALUES ('took off','','a',0),('took off','','z',0),('急いで','','b',0);`)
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
	db := lessontest.NewLexicon(t, ":memory:")
	_, err := db.Exec(`INSERT INTO senses VALUES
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

func TestJapaneseVerbStemLookup(t *testing.T) {
	db := lessontest.NewLexicon(t, ":memory:")
	_, err := db.Exec(`INSERT INTO senses VALUES ('a','ja','預ける','entrust','あずける'),
          ('b','ja','名前','name','なまえ'),('c','ja','猫','cat','ねこ'),('d','ja','する','do','する');
        INSERT INTO forms VALUES ('預け','','a',-2),('名前ます','','b',0),
          ('猫ます','ねこます','c',1),('し','','d',-2);
        INSERT INTO usage_hints VALUES ('a','Ichidan verb','',''),('b','noun','',''),('c','Godan verb','',''),('d','suru verb','','');`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ term, id string }{
		{"預け", "a"}, {"し", "d"}, {"預", ""}, {"名前", ""}, {"猫", ""},
	} {
		hits, err := Search(t.Context(), db, Lookup{Lang: "ja", Lemma: tc.term})
		if err != nil {
			t.Fatal(err)
		}
		// Exact lemma matches are allowed. They must not be stem matches.
		if tc.id == "" && (tc.term == "名前" || tc.term == "猫") {
			if len(hits) != 1 || hits[0].Lemma != tc.term {
				t.Errorf("%q: %v", tc.term, hits)
			}
		} else if tc.id == "" && len(hits) != 0 || tc.id != "" && (len(hits) != 1 || hits[0].ID != tc.id) {
			t.Errorf("%q: %v", tc.term, hits)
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
		{"ja", "預け", "預ける"}, {"ja", "食べ", "食べる"},
	} {
		t.Run(tc.surface, func(t *testing.T) {
			hits, err := Search(ctx, db, Lookup{Lang: tc.lang, Lemma: tc.surface})
			if err != nil {
				t.Fatal(err)
			}
			for _, hit := range hits {
				if hit.Lemma == tc.lemma {
					if ok, err := lexicon.ValidSurface(ctx, db, tc.lang, hit.ID, hit.Lemma, tc.surface); err != nil || !ok {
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

func TestEnglishProperNounsAndCommonWordsShareSurfaceEvidence(t *testing.T) {
	db := lessontest.NewLexicon(t, ":memory:")
	if _, err := db.Exec(`INSERT INTO senses VALUES
 ('month','en','May','fifth month',''),('modal','en','may','possibility','');`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		term   string
		months bool
	}{
		{"may", false}, {"May", true}, {"MAY", false},
	} {
		hits, err := Search(t.Context(), db, Lookup{Lang: "en", Lemma: tc.term})
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		for _, hit := range hits {
			seen[hit.ID] = true
		}
		for id, lemma := range map[string]string{"month": "May", "modal": "may"} {
			valid, err := lexicon.ValidSurface(t.Context(), db, "en", id, lemma, tc.term)
			want := id == "modal" || tc.months
			if err != nil || valid != want || seen[id] != want {
				t.Errorf("%s -> %s, lookup=%t valid=%t err=%v", tc.term, id, seen[id], valid, err)
			}
		}
	}
}
