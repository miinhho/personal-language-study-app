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
	_, err := db.Exec(`INSERT INTO senses VALUES (11,'verb','ja','預ける','entrust','あずける'),(12,'noun','ja','預け','deposit','あずけ'),
          (13,'other','en','預け','other language',''),(14,'false','ja','名詞','noun','めいし');
        INSERT INTO forms VALUES ('預け','',11,-2),('預け','あずけ',12,1),
          ('預けます','',14,0);
        INSERT INTO usage_hints VALUES (11,'Ichidan verb','',''),(14,'noun','','');
        INSERT INTO embeddings VALUES (11,CAST(X'01' || zeroblob(767) AS BLOB)),(12,CAST(X'02' || zeroblob(767) AS BLOB)),(13,CAST(X'03' || zeroblob(767) AS BLOB)),(14,CAST(X'04' || zeroblob(767) AS BLOB));`)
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
	_, err := db.Exec(`INSERT INTO senses VALUES(11,'a','en','take off','leave',''),(12,'b','en','take off','remove',''),(13,'c','ja','急ぐ','hurry','いそぐ');
 INSERT INTO forms VALUES('took off','',11,0),('急いで','',13,0);`)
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
		(11,'leave','en','take off','depart',''),(12,'remove','en','take off','remove',''),
		(13,'hurry','ja','急ぐ','hurry','いそぐ'),(14,'other','en','急いで','hurry',''),
		(15,'noun','ja','預け','deposit','あずけ'),(16,'verb','ja','預ける','deposit','あずける');
		INSERT INTO forms VALUES ('take off','',11,1),('took off','',11,0),
		('急いで','',13,0),('預け','',16,-2);`)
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
		INSERT INTO senses SELECT NULL,printf('id%02d',i),'en','run',printf('definition %d',i),'' FROM seq;`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := lexicon.ResolveGloss(t.Context(), db, "en", "run", "definition 51")
	if err != nil || got.ID != "id51" {
		t.Fatal(got, err)
	}
	if _, err := db.Exec("UPDATE senses SET gloss='definition 1' WHERE public_id='id51'"); err != nil {
		t.Fatal(err)
	}
	if _, err := lexicon.ResolveGloss(t.Context(), db, "en", "run", "definition 1"); err != sql.ErrNoRows {
		t.Fatalf("ambiguous across two pages: %v", err)
	}
}

func TestJapaneseStemRequiresDictionaryEvidence(t *testing.T) {
	db := lessontest.NewLexicon(t, ":memory:")
	_, err := db.Exec(`INSERT INTO senses VALUES (11,'a','ja','預ける','entrust','あずける'),(12,'b','ja','名前','name','なまえ'),(13,'c','ja','猫','cat','ねこ'),(14,'d','ja','する','do','する'),(15,'e','ja','覚ます','wake','さます');
        INSERT INTO forms VALUES ('預け','',11,-2),('名ます','',12,0),('犬ます','いぬます',13,1),('し','',14,-2),('さます','',15,0);
        INSERT INTO usage_hints VALUES (11,'Ichidan verb','',''),(12,'noun','',''),(13,'Godan verb','',''),(14,'suru verb','',''),(15,'Godan verb','','');`)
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
	_, err := db.Exec(`INSERT INTO senses VALUES (11,'a-base','ja','貰う','receive','もらう'),(12,'z-independent','ja','もらえる','can receive','もらえる');
        INSERT INTO forms VALUES ('もらえる','',11,-1),('もらえます','',11,-1),
            ('もらえる','もらえる',12,1),('もらえます','',12,0);
        INSERT INTO usage_hints VALUES (11,'Godan verb','',''),(12,'Ichidan verb','','');`)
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

func TestRelatedSensesUsePublicIDsAndKindNamesBeforePaging(t *testing.T) {
	db := lessontest.NewLexicon(t, ":memory:")
	_, err := db.Exec(`INSERT INTO senses VALUES
		(1,'source','en','source','origin',''),(2,'z','en','z','last',''),
		(3,'a','en','a','first',''),(4,'other','ja','他','other','ほか');
		INSERT INTO relation_kinds VALUES (1,'synonym'),(2,'embedding');
		INSERT INTO relations VALUES (1,4,1,16777216),(1,2,1,123.5),(1,3,1,123.5),(1,3,2,123.5);`)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if hits, err := lexicon.LemmaSenses(ctx, db, "en", "1", 0); err != nil || len(hits) != 0 {
		t.Fatalf("internal ID exposed as lookup key: %v %v", hits, err)
	}
	hits, err := lexicon.RelatedSenses(ctx, db, "en", "source", 1)
	if err != nil || len(hits) != 2 || hits[0].ID != "a" || hits[0].Relation != "synonym" ||
		hits[0].Score != 123.5/16777216 || hits[1].ID != "z" {
		t.Fatalf("wrong page, tie order or score: %v %v", hits, err)
	}
}
