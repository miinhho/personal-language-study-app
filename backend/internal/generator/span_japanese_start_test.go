package generator

import (
	"database/sql"
	"os"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

func TestJapaneseSupportedStartsUseMorphology(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE senses(id,lang,lemma);
		CREATE TABLE forms(lemma,sense);
		CREATE TABLE usage_hints(sense,part_of_speech);
		INSERT INTO senses VALUES ('new','ja','新しい'),('print','ja','印刷'),
		  ('speak','ja','話せる'),('little','ja','少し'),('not','ja','ない'),
		  ('finish','ja','済む'),('shake','ja','震える'),('handling','ja','取り扱い');
		INSERT INTO forms VALUES ('印刷した','print'),('話せて','speak'),('震えた','shake');
		INSERT INTO usage_hints VALUES ('new','adjective'),('print','noun, noun or participle which takes the aux. verb suru'),
		  ('speak','Ichidan verb'),('little','adverb'),('not','auxiliary adjective'),
		  ('finish','Godan verb'),('shake','Ichidan verb'),('handling','noun');`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		text, next string
		want       bool
	}{
		{"新しい切符", "切符", true},
		{"印刷した写真", "写真", true},
		{"話せてうれしい", "うれしい", true},
		{"少し心配", "心配", true},
		{"乗り換えのない直通", "直通", true},
		{"済むから助かる", "助かる", true},
		{"震えた声", "声", true},
		{"東京駅", "駅", false},
		{"おから豆腐", "豆腐", false},
		{"取り扱い説明", "説明", false},
		{"震え声", "声", false},
	} {
		r := []rune(tc.text)
		at := len([]rune(tc.text[:strings.Index(tc.text, tc.next)]))
		starts, err := japaneseSupportedStarts(t.Context(), db, r)
		if err != nil || starts[at] != tc.want {
			t.Errorf("%q before %q: got %v, error %v", tc.text, tc.next, starts[at], err)
		}
	}
}

func TestJapaneseSupportedStartsRealLexicon(t *testing.T) {
	path := os.Getenv("STUDY_LOOKUP_DB")
	if path == "" {
		t.Skip("set STUDY_LOOKUP_DB to verify the production dictionary")
	}
	lex, err := database.OpenLexicon(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer lex.Close()
	for _, tc := range []struct {
		text, next string
		want       bool
	}{
		{"新しい切符", "切符", true},
		{"印刷した写真", "写真", true},
		{"話せてうれしい", "うれしい", true},
		{"少し心配", "心配", true},
		{"乗り換えのない直通", "直通", true},
		{"済むから助かる", "助かる", true},
		{"東京駅", "駅", false},
		{"おから豆腐", "豆腐", false},
		{"取り扱い説明", "説明", false},
		{"震え声", "声", false},
	} {
		at := len([]rune(tc.text[:strings.Index(tc.text, tc.next)]))
		starts, err := japaneseSupportedStarts(t.Context(), lex, []rune(tc.text))
		if err != nil || starts[at] != tc.want {
			t.Errorf("%q before %q: got %v, error %v", tc.text, tc.next, starts[at], err)
		}
	}
}
