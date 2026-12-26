package database

import (
	"database/sql"
	"testing"
)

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
		got, err := ValidSurface(t.Context(), db, tc.lang, tc.sense, tc.lemma, tc.surface)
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
		got, err := ValidSurface(t.Context(), db, "ja", tc.sense, tc.lemma, tc.surface)
		if err != nil || got != tc.want {
			t.Errorf("%+v: %v %v", tc, got, err)
		}
	}
}
