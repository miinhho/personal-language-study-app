package database_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/mattn/go-sqlite3"
	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
)

func TestOpenLexiconRequiresReadableSchemaAndPreventsWrites(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "lexicon.sqlite")
	setup := lessontest.NewLexicon(t, path)
	if _, err := setup.Exec("INSERT INTO senses VALUES(11,'id','en','train','old','')"); err != nil {
		t.Fatal(err)
	}
	const update = "UPDATE senses SET gloss=gloss||'!' WHERE public_id='id'"
	if _, err := setup.Exec(update); err != nil {
		t.Fatal(err)
	}
	db, err := database.OpenLexicon(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(update); err == nil {
		t.Fatal("opened writable lexicon")
	} else {
		var sqlite sqlite3.Error
		if !errors.As(err, &sqlite) || sqlite.Code != sqlite3.ErrReadonly {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	var gloss string
	if err := setup.QueryRow("SELECT gloss FROM senses WHERE public_id='id'").Scan(&gloss); err != nil || gloss != "old!" {
		t.Fatal(gloss, err)
	}
	if _, err := setup.Exec("PRAGMA user_version=2"); err != nil {
		t.Fatal(err)
	}
	if old, err := database.OpenLexicon(ctx, path); err == nil {
		old.Close()
		t.Fatal("accepted wrong dictionary format")
	}
	if _, err := setup.Exec("PRAGMA user_version=3; ALTER TABLE forms DROP COLUMN ordinal"); err != nil {
		t.Fatal(err)
	}
	if partial, err := database.OpenLexicon(ctx, path); err == nil {
		partial.Close()
		t.Fatal("incomplete dictionary silently disabled form ranking")
	}
}
