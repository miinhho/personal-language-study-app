package database

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
)

// Exercise the original creation path so the fixtures include the real
// version history, indexes, constraints and intermediate checkpoint tables.
func legacyStore(t *testing.T, path string, version int64) *sql.DB {
	t.Helper()
	db, err := connect(path, "_foreign_keys=on")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	legacy, err := migrationProvider(db, "migrations/legacy")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.UpTo(t.Context(), version); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestOpenRefusesForeignOrMixedFilesBeforeWriting(t *testing.T) {
	ctx := t.Context()
	for _, kind := range []string{"dictionary", "foreign", "mixed", "future"} {
		t.Run(kind, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "original.sqlite")
			db, err := connect(path, "mode=rwc")
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if kind == "mixed" || kind == "future" {
				if err := migrate(ctx, db); err != nil {
					t.Fatal(err)
				}
				if err := publication.Save(ctx, db, migrationPractice("kept", "My lesson.")); err != nil {
					t.Fatal(err)
				}
			}
			query := `CREATE TABLE senses(id,lang,lemma,gloss,reading);
				INSERT INTO senses VALUES('id','en','term','definition','')`
			switch kind {
			case "foreign":
				query = "CREATE TABLE notes(text); INSERT INTO notes VALUES('keep')"
			case "future":
				query = "UPDATE goose_db_version SET version_id=999 WHERE version_id>0"
			}
			if _, err := db.Exec(query); err != nil {
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if opened, err := Open(ctx, path); err == nil {
				opened.Close()
				t.Fatal("accepted invalid study database")
			}
			if kind == "mixed" {
				if lex, err := OpenLexicon(ctx, path); err == nil {
					lex.Close()
					t.Fatal("accepted study data as dictionary")
				}
				if err := Restore(ctx, path, filepath.Join(t.TempDir(), "restored.sqlite")); err == nil {
					t.Fatal("restored a mixed database")
				}
			}
			if after, err := os.ReadFile(path); err != nil || !bytes.Equal(before, after) {
				t.Fatal("changed original database or journal mode", err)
			}
		})
	}
}

func TestOpenEmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.sqlite")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	db, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := studySchema(t.Context(), db); err != nil {
		t.Fatal(err)
	}
}

func TestResumeInterruptedFirstLaunch(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "initial.sqlite")
	db, err := connect(path, "mode=rwc")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	provider, err := migrationProvider(db, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	if current, _, err := provider.GetVersions(ctx); err != nil || current != 0 {
		t.Fatal(current, err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if err := studySchema(ctx, reopened); err != nil {
		t.Fatal(err)
	}
}

func TestBaselineMatchesUpgradedDatabases(t *testing.T) {
	ctx := t.Context()
	fresh, err := Open(ctx, filepath.Join(t.TempDir(), "fresh.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	var earlySteps int
	if err := fresh.QueryRow("SELECT count(*) FROM goose_db_version WHERE version_id BETWEEN 1 AND ?", baselineVersion-1).Scan(&earlySteps); err != nil || earlySteps != 0 {
		t.Fatal("empty install ran pre-release migrations", earlySteps, err)
	}
	schema := func(t *testing.T, db *sql.DB) string {
		t.Helper()
		var ddl string
		if err := db.QueryRow(`SELECT group_concat(sql, char(10) ORDER BY type,name)
            FROM sqlite_schema WHERE name NOT LIKE 'sqlite_%'`).Scan(&ddl); err != nil {
			t.Fatal(err)
		}
		// SQLite quotes identifiers when applying ALTER TABLE RENAME.
		return strings.Join(strings.Fields(strings.ReplaceAll(ddl, `"`, "")), " ")
	}
	want := schema(t, fresh)
	for v := int64(1); v <= baselineVersion; v++ {
		t.Run(fmt.Sprintf("v%d", v), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "upgrade.sqlite")
			old := legacyStore(t, path, v)
			if err := publication.Save(ctx, old, migrationPractice("existing", "Still here.")); err != nil {
				t.Fatal(err)
			}
			if err := old.Close(); err != nil {
				t.Fatal(err)
			}
			db, err := Open(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if got := schema(t, db); got != want {
				t.Fatalf("upgrade differs from fresh install: %s", got)
			}
			if n, err := learner.Unread(ctx, db, "en"); err != nil || n != 1 {
				t.Fatal("lost existing practice", n, err)
			}
		})
	}
}

func TestOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "개인 자료 #1", "test.sqlite")
	for i := 0; i < 2; i++ {
		db, err := Open(context.Background(), path)
		if err != nil {
			t.Fatal(err)
		}
		var fk int
		if err := db.QueryRow("PRAGMA foreign_keys").Scan(&fk); err != nil || fk != 1 {
			t.Fatalf("foreign keys: %d, %v", fk, err)
		}
		if i == 0 {
			if _, err := db.Exec("CREATE TABLE sample(id INTEGER PRIMARY KEY); INSERT INTO sample VALUES (1)"); err != nil {
				t.Fatal(err)
			}
		}
		var id int
		if err := db.QueryRow("SELECT id FROM sample").Scan(&id); err != nil || id != 1 {
			t.Fatalf("persisted row: %d, %v", id, err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
