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
