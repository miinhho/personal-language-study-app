package lexicon_test

import (
	"bytes"
	"database/sql"
	"os"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/lexicon"
)

func TestStemCuesUseSameSensesAsLookup(t *testing.T) {
	ctx := t.Context()
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TABLE senses(id TEXT PRIMARY KEY,lang,lemma,gloss,reading);
        CREATE TABLE forms(lemma,reading,sense,ordinal);
        CREATE TABLE usage_hints(sense,part_of_speech);
        CREATE TABLE embeddings(sense TEXT PRIMARY KEY,vector BLOB);
        INSERT INTO senses VALUES ('verb','ja','預ける','entrust','あずける'),('noun','ja','預け','deposit','あずけ'),
          ('other','en','預け','other language',''),('false','ja','名詞','noun','めいし');
        INSERT INTO forms VALUES ('預けます','','verb',0),('預け','あずけ','noun',1),
          ('預けます','','false',0);
        INSERT INTO usage_hints VALUES ('verb','Ichidan verb'),('false','noun');
        INSERT INTO embeddings VALUES ('verb',X'01'),('noun',X'02'),('other',X'03'),('false',X'04');`)
	if err != nil {
		t.Fatal(err)
	}
	hits, err := lexicon.Candidates(ctx, db, "ja", "預け")
	if err != nil || len(hits) != 2 || hits[0].Sense.ID != "noun" || hits[1].Sense.ID != "verb" {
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
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE senses(id,lang,lemma);
 CREATE TABLE forms(lemma,sense);
 INSERT INTO senses VALUES('a','en','take off'),('b','en','take off'),('c','ja','急ぐ');
 INSERT INTO forms VALUES('took off','a'),('急いで','c');`)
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

func TestJapaneseVerbStemRequiresGeneratedPoliteForm(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE senses(id,lang,lemma);
        CREATE TABLE forms(lemma, sense, ordinal);
        CREATE TABLE usage_hints(sense, part_of_speech);
        INSERT INTO senses VALUES ('a','ja','預ける'),('b','ja','名前'),('c','ja','猫'),('d','ja','する');
        INSERT INTO forms VALUES ('預けます','a',0),('名ます','b',0),('犬ます','c',1),('します','d',0),('ます','d',0);
        INSERT INTO usage_hints VALUES ('a','Ichidan verb'),('b','noun'),('c','Godan verb'),('d','suru verb');`)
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
	} {
		got, err := lexicon.ValidSurface(t.Context(), db, "ja", tc.sense, tc.lemma, tc.surface)
		if err != nil || got != tc.want {
			t.Errorf("%+v: %v %v", tc, got, err)
		}
	}
}

func TestJapaneseDerivedFormsRankAfterIndependentSenses(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE senses(id,lang,lemma,gloss,reading);
        CREATE TABLE forms(lemma,reading,sense,ordinal);
        CREATE TABLE usage_hints(sense,part_of_speech);
        INSERT INTO senses VALUES ('a-base','ja','貰う','receive','もらう'),('z-independent','ja','もらえる','can receive','もらえる');
        INSERT INTO forms VALUES ('もらえる','','a-base',-1),('もらえます','','a-base',-1),
            ('もらえる','もらえる','z-independent',1),('もらえます','','z-independent',0);
        INSERT INTO usage_hints VALUES ('a-base','Godan verb'),('z-independent','Ichidan verb');`)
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
