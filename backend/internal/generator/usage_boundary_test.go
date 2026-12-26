package generator

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func japaneseBoundaryLexicon(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "lexicon.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec(`CREATE TABLE senses(id,lang,lemma);
        CREATE TABLE forms(lemma,sense,ordinal);
        CREATE TABLE usage_hints(sense,part_of_speech);
        INSERT INTO senses VALUES ('noun','ja','乗り換え'),('verb','ja','乗り換える'),
          ('study','ja','勉強'),('other','ja','別');
        INSERT INTO usage_hints VALUES ('noun','noun (common), noun or participle which takes the aux. verb suru'),
          ('verb','Ichidan verb, transitive verb'),('study','noun (common), noun or participle which takes the aux. verb suru'),
          ('other','noun');
        INSERT INTO forms VALUES ('乗り換えます','verb',0),('乗り換えた','verb',0),('乗り換える','verb',1),('乗り換えれば','verb',0),
          ('乗り換えて','verb',0),('勉強します','study',0),('別ます','other',0),('別た','other',0);`)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestPipelineJapaneseUsageBoundary(t *testing.T) {
	path := os.Getenv("STUDY_LOOKUP_DB")
	if path == "" {
		t.Skip("set STUDY_LOOKUP_DB to the pipeline database")
	}
	lex, err := database.OpenLexicon(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer lex.Close()
	for _, tc := range []struct {
		text, surface string
		valid         bool
	}{
		{"乗り換えれば便利です。", "乗り換え", false},
		{"乗り換える。", "乗り換える", true},
		{"乗り換えます。", "乗り換え", false},
		{"乗り換えの案内", "乗り換え", true},
		{"乗り換え先", "乗り換え", true},
		{"勉強します。", "勉強", true},
	} {
		pos := strings.Index(tc.text, tc.surface)
		start := len(utf16.Encode([]rune(tc.text[:pos])))
		u := wire.Usage{Start: start, End: start + len(utf16.Encode([]rune(tc.surface))), Surface: tc.surface}
		err := checkUsageBoundary(t.Context(), lex, "ja", tc.text, u)
		if (err == nil) != tc.valid {
			t.Errorf("%q in %q: %v", tc.surface, tc.text, err)
		}
	}
}

func TestJapaneseUsageBoundary(t *testing.T) {
	lex := japaneseBoundaryLexicon(t)
	for _, tc := range []struct {
		text, surface string
		valid         bool
	}{
		{"乗り換えます。", "乗り換え", false},
		{"乗り換えた。", "乗り換え", false},
		{"乗り換えれば。", "乗り換え", false},
		{"乗り換えてから", "乗り換え", false},
		{"乗り換えます。", "乗り換えます", true},
		{"乗り換える。", "乗り換える", true},
		{"乗り換えの案内", "乗り換え", true},
		{"乗り換え先", "乗り換え", true},
		{"勉強します。", "勉強", true},
		{"別た", "別", true},
		{"🚆乗り換えますか。", "乗り換え", false},
	} {
		pos := strings.Index(tc.text, tc.surface)
		start := len(utf16.Encode([]rune(tc.text[:pos])))
		u := wire.Usage{Start: start, End: start + len(utf16.Encode([]rune(tc.surface))), Surface: tc.surface}
		err := checkUsageBoundary(t.Context(), lex, "ja", tc.text, u)
		if (err == nil) != tc.valid {
			t.Errorf("%q in %q: %v", tc.surface, tc.text, err)
		}
	}
}

func TestJapaneseClippedUsageRejectedInParseAndCorrection(t *testing.T) {
	lex := japaneseBoundaryLexicon(t)
	p := wire.Practice{ID: "ja-test", Lang: "ja", Title: "환승", Category: "교통", Situation: "역에서", CreatedAt: 1,
		Lines: []wire.Line{
			{Text: "乗り換えます。", Reading: "のりかえます。", Translation: "환승해요.", Uses: []wire.Usage{{Start: 0, End: 4, Surface: "乗り換え", Lemma: "乗り換え", Sense: "noun", Meaning: "환승"}}},
			{Mine: true, Text: "はい。", Reading: "はい。", Translation: "네.", Uses: []wire.Usage{}},
		}}
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(t.Context(), lex, strings.NewReader(string(data)), ""); err == nil || !strings.Contains(err.Error(), "Japanese verb inflection") {
		t.Fatalf("parse accepted clipped usage: %v", err)
	}
	if _, err := applyCorrection(t.Context(), lex, p, `{"edits":[{"line":0,"field":"translation","value":"환승합니다."}]}`); err == nil || !strings.Contains(err.Error(), "Japanese verb inflection") {
		t.Fatalf("correction accepted clipped usage: %v", err)
	}
}
