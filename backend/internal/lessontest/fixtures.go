// Package lessontest supplies lesson and lexicon fixtures to tests only.
package lessontest

import (
	"database/sql"
	"os"
	"testing"

	_ "github.com/mattn/go-sqlite3"
	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
)

func Lexicon(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec(`CREATE TABLE senses(id,lang,lemma,gloss,reading);
		CREATE TABLE forms(lemma,sense,ordinal);
		INSERT INTO senses VALUES ('bank','en','bank on','rely on',''),('train','en','train','rail vehicle',''),
		('arrive','ja','間に合う','arrive in time','まにあう');
		INSERT INTO forms VALUES ('trains','train',1);`)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func Draft(category string) lesson.Draft {
	return lesson.Draft{Title: "도움을 부탁할 때", Category: category, Situation: "친구에게 도움을 부탁하는 상황",
		Lines: []lesson.Line{
			{Mine: true, Text: "I can bank on you.", Translation: "너를 믿고 의지할 수 있어.",
				Uses:   []lesson.Use{{Surface: "bank on", Lemma: "bank on", Sense: "bank", Meaning: "의지하다"}},
				Chunks: []lesson.Chunk{{Surface: "bank on you", Meaning: "너를 믿고 의지하다"}}},
			{Text: "Sure.", Translation: "물론이지.", Uses: []lesson.Use{}, Chunks: []lesson.Chunk{}},
		}}
}

func LocalLexicon(t *testing.T) *sql.DB {
	t.Helper()
	path := os.Getenv("STUDY_LOOKUP_DB")
	if path == "" {
		t.Skip("set STUDY_LOOKUP_DB to the local lexicon")
	}
	db, err := database.OpenLexicon(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}
