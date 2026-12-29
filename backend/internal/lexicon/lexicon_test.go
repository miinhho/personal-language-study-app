package lexicon_test

import (
	"bytes"
	"database/sql"
	"os"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
	"github.com/miinhho/personal-language-study-app/backend/internal/lexicon"
)

func TestStemCuesUseSameSensesAsLookup(t *testing.T) {
	ctx := t.Context()
	db := lessontest.NewLexicon(t, ":memory:")
	_, err := db.Exec(`INSERT INTO senses VALUES ('verb','ja','預ける','entrust','あずける'),('noun','ja','預け','deposit','あずけ'),
          ('other','en','預け','other language',''),('false','ja','名詞','noun','めいし');
        INSERT INTO forms VALUES ('預け','','verb',-2),('預け','あずけ','noun',1),
          ('預けます','','false',0);
        INSERT INTO usage_hints VALUES ('verb','Ichidan verb','',''),('false','noun','','');
        INSERT INTO embeddings VALUES ('verb',X'01'),('noun',X'02'),('other',X'03'),('false',X'04');`)
	if err != nil {
		t.Fatal(err)
	}
	hits, err := lexicon.Candidates(ctx, db, "ja", "預け")
	if err != nil || len(hits) != 2 || hits[0].Sense.ID != "noun" || hits[1].Sense.ID != "verb" ||
		hits[0].Sense.PartOfSpeech != "" || hits[1].Sense.PartOfSpeech != "Ichidan verb" {
		t.Fatalf("candidates=%+v err=%v", hits, err)
	}
	cues, err := lexicon.CueVectors(ctx, db, "ja", "預け")
	if err != nil || len(cues) != len(hits) {
		t.Fatalf("cues=%v err=%v", cues, err)
	}
	for _, hit := range hits {
		if !bytes.Equal(cues[0], hit.Vector) && !bytes.Equal(cues[1], hit.Vector) {
			t.Fatalf("missing cue for %s", hit.Sense.ID)
		}
	}
}

func TestValidSurface(t *testing.T) {
	db := lessontest.NewLexicon(t, ":memory:")
	_, err := db.Exec(`INSERT INTO senses VALUES('a','en','take off','leave',''),('b','en','take off','remove',''),('c','ja','急ぐ','hurry','いそぐ');
 INSERT INTO forms VALUES('took off','','a',0),('急いで','','c',0);`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		lang, sense, lemma, surface string
		want                        bool
	}{
		{"en", "a", "take off", "TAKE  OFF", true},
		{"en", "a", "take off", "Took  off", true},
		{"en", "b", "take off", "Took off", false},
		{"en", "a", "took off", "took off", false},
		{"en", "a", "take off", "a", false},
		{"ja", "c", "急ぐ", "急いて\u3099", true},
		{"en", "c", "急ぐ", "急ぐ", false},
	} {
		got, err := lexicon.ValidSurface(t.Context(), db, tc.lang, tc.sense, tc.lemma, tc.surface)
		if err != nil || got != tc.want {
			t.Errorf("%+v: %v, %v", tc, got, err)
		}
	}
}

func TestResolveGlossUsesOnlyEvidenceForTheQuotedForm(t *testing.T) {
	db := lessontest.NewLexicon(t, ":memory:")
	_, err := db.Exec(`INSERT INTO senses VALUES
		('leave','en','take off','depart',''),('remove','en','take off','remove',''),
		('hurry','ja','急ぐ','hurry','いそぐ'),('other','en','急いで','hurry',''),
		('noun','ja','預け','deposit','あずけ'),('verb','ja','預ける','deposit','あずける');
		INSERT INTO forms VALUES ('take off','','leave',1),('took off','','leave',0),
		('急いで','','hurry',0),('預け','','verb',-2);`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ lang, surface, gloss, id, lemma string }{
		{"en", "TAKE  OFF", "depart", "leave", "take off"},
		{"en", "Took off", "depart", "leave", "take off"},
		{"en", "Took off", "remove", "", ""},
		{"en", "Took off", "Depart", "", ""},
		{"en", "leave", "depart", "", ""}, // ID lookup is not surface evidence.
		{"ja", "急いて\u3099", "hurry", "hurry", "急ぐ"},
		{"ja", "預け", "deposit", "", ""}, // Stem and noun share the gloss.
	} {
		got, err := lexicon.ResolveGloss(t.Context(), db, tc.lang, tc.surface, tc.gloss)
		if tc.id == "" {
			if err != sql.ErrNoRows {
				t.Errorf("%+v: unexpected match or failure: %+v, %v", tc, got, err)
			}
		} else if err != nil || got.ID != tc.id || got.Lemma != tc.lemma {
			t.Errorf("%+v: %+v, %v", tc, got, err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := lexicon.ResolveGloss(t.Context(), db, "en", "take off", "depart"); err == nil || err == sql.ErrNoRows {
		t.Fatalf("lost dictionary failure: %v", err)
	}
}

func TestResolveGlossChecksAmbiguityBeyondLookupPage(t *testing.T) {
	db := lessontest.NewLexicon(t, ":memory:")
	_, err := db.Exec(`WITH RECURSIVE seq(i) AS (VALUES (1) UNION ALL SELECT i+1 FROM seq WHERE i<51)
		INSERT INTO senses SELECT printf('id%02d',i),'en','run',printf('definition %d',i),'' FROM seq;`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := lexicon.ResolveGloss(t.Context(), db, "en", "run", "definition 51")
	if err != nil || got.ID != "id51" {
		t.Fatal(got, err)
	}
	if _, err := db.Exec("UPDATE senses SET gloss='definition 1' WHERE id='id51'"); err != nil {
		t.Fatal(err)
	}
	if _, err := lexicon.ResolveGloss(t.Context(), db, "en", "run", "definition 1"); err != sql.ErrNoRows {
		t.Fatalf("ambiguous across two pages: %v", err)
	}
}

func TestJapaneseStemRequiresDictionaryEvidence(t *testing.T) {
	db := lessontest.NewLexicon(t, ":memory:")
	_, err := db.Exec(`INSERT INTO senses VALUES ('a','ja','預ける','entrust','あずける'),('b','ja','名前','name','なまえ'),('c','ja','猫','cat','ねこ'),('d','ja','する','do','する'),('e','ja','覚ます','wake','さます');
        INSERT INTO forms VALUES ('預け','','a',-2),('名ます','','b',0),('犬ます','いぬます','c',1),('し','','d',-2),('さます','','e',0);
        INSERT INTO usage_hints VALUES ('a','Ichidan verb','',''),('b','noun','',''),('c','Godan verb','',''),('d','suru verb','',''),('e','Godan verb','','');`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		sense, lemma, surface string
		want                  bool
	}{
		{"a", "預ける", "預け", true},
		{"d", "する", "し", true},
		{"a", "預ける", "預", false},
		{"b", "名前", "名前", true},
		{"b", "名前", "名", false},
		{"c", "猫", "猫", true},
		{"c", "猫", "犬", false},
		{"d", "する", "", false},
		{"e", "覚ます", "さ", false},
	} {
		got, err := lexicon.ValidSurface(t.Context(), db, "ja", tc.sense, tc.lemma, tc.surface)
		if err != nil || got != tc.want {
			t.Errorf("%+v: %v %v", tc, got, err)
		}
	}
}

func TestJapaneseDerivedFormsRankAfterIndependentSenses(t *testing.T) {
	db := lessontest.NewLexicon(t, ":memory:")
	_, err := db.Exec(`INSERT INTO senses VALUES ('a-base','ja','貰う','receive','もらう'),('z-independent','ja','もらえる','can receive','もらえる');
        INSERT INTO forms VALUES ('もらえる','','a-base',-1),('もらえます','','a-base',-1),
            ('もらえる','もらえる','z-independent',1),('もらえます','','z-independent',0);
        INSERT INTO usage_hints VALUES ('a-base','Godan verb','',''),('z-independent','Ichidan verb','','');`)
	if err != nil {
		t.Fatal(err)
	}
	for _, term := range []string{"もらえる", "もらえます"} {
		hits, err := lexicon.LemmaSenses(t.Context(), db, "ja", term, 0)
		if err != nil || len(hits) != 2 || hits[0].ID != "z-independent" || hits[1].ID != "a-base" {
			t.Fatalf("%s: %+v %v", term, hits, err)
		}
		if ok, err := lexicon.ValidSurface(t.Context(), db, "ja", "a-base", "貰う", term); err != nil || !ok {
			t.Fatalf("derived surface: %t %v", ok, err)
		}
		if ok, err := lexicon.ValidSurface(t.Context(), db, "ja", "z-independent", "もらえる", "もらえた"); err != nil || ok {
			t.Fatalf("unregistered surface: %t %v", ok, err)
		}
	}
}

func TestPipelineJapanesePotentialRanking(t *testing.T) {
	path := os.Getenv("STUDY_LOOKUP_DB")
	if path == "" {
		t.Skip("set STUDY_LOOKUP_DB to the pipeline database")
	}
	db, err := database.OpenLexicon(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	hits, err := lexicon.LemmaSenses(t.Context(), db, "ja", "もらえます", 0)
	if err != nil {
		t.Fatal(err)
	}
	independent, base := -1, -1
	for i, hit := range hits {
		if hit.ID == "ja-4f5e7be3fbad0e4f8f1ab4f6" {
			independent = i
		}
		if hit.ID == "ja-c9757d692b665f2ec56e2da2" {
			base = i
		}
	}
	if independent < 0 || base <= independent {
		t.Fatalf("unexpected potential ranking: %+v", hits)
	}
	for _, tc := range []struct {
		sense, lemma, surface string
		valid                 bool
	}{
		{"ja-c9757d692b665f2ec56e2da2", "貰う", "もらえます", true},
		{"ja-c9757d692b665f2ec56e2da2", "貰う", "もらえますか", false},
		{"ja-c9757d692b665f2ec56e2da2", "貰う", "買えます", false},
	} {
		valid, err := lexicon.ValidSurface(t.Context(), db, "ja", tc.sense, tc.lemma, tc.surface)
		if err != nil || valid != tc.valid {
			t.Errorf("%+v: %t %v", tc, valid, err)
		}
	}
}
