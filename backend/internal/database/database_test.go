package database

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/mattn/go-sqlite3"
)

func TestRelayMigrationKeepsExistingAndBackedUpLearningRecords(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	live := filepath.Join(dir, "study.sqlite")
	original, err := connect(live, "mode=rwc")
	if err != nil {
		t.Fatal(err)
	}
	defer original.Close()
	provider, err := migrationProvider(original)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 1); err != nil {
		t.Fatal(err)
	}
	payload, err := os.ReadFile("../../../contracts/generation.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := original.Exec("INSERT INTO events(id,payload,received_at) VALUES(json_extract(?,'$.id'),?,3)", string(payload), string(payload)); err != nil {
		t.Fatal(err)
	}
	practice, err := os.ReadFile("../../../contracts/practice-ja.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := original.Exec(`INSERT INTO situations VALUES(1,'category','scene');
        INSERT INTO practices VALUES('ja-train','ja','title',1,1780000000000,'fingerprint');
        INSERT INTO outbox(id,payload,created_at,acked_at) VALUES('ja-train',?,1780000000000,42)`, string(practice)); err != nil {
		t.Fatal(err)
	}
	if err := original.Close(); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(dir, "pre-update.sqlite")
	restored := filepath.Join(dir, "recovered.sqlite")
	if err := Backup(ctx, live, backup); err != nil {
		t.Fatal(err)
	}
	if err := Restore(ctx, backup, restored); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{live, restored} {
		db, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		var stored string
		var ack int
		if err := db.QueryRow("SELECT d.payload,o.acked_at FROM practice_documents d JOIN outbox o USING(id) WHERE d.id='ja-train'").Scan(&stored, &ack); err != nil || stored != string(practice) || ack != 42 {
			t.Fatalf("%s: changed practice or receipt: %v", path, err)
		}
		var batches int
		if err := db.QueryRow("SELECT payload, (SELECT count(*) FROM uplink_batches) FROM events WHERE received_at=3").Scan(&stored, &batches); err != nil || stored != string(payload) || batches != 0 {
			t.Fatal(path, stored, batches, err)
		}
	}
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
				if _, err := db.Exec("INSERT INTO events(id,payload,received_at) VALUES ('kept','{}',1)"); err != nil {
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

// Simulate interruption after the metadata commit. The first real study
// write and a subsequent reopen must both work, even on a non-ASCII path.
func TestFirstLaunchCanResumeAndKeepAReceivedEvent(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "개인 자료 #1.sqlite")
	db, err := connect(path, "mode=rwc")
	if err != nil {
		t.Fatal(err)
	}
	provider, err := migrationProvider(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := provider.GetVersions(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("INSERT INTO tags VALUES ('absent','고립')"); err == nil {
		t.Fatal("orphaned tag stored")
	} else {
		var sqliteErr sqlite3.Error
		if !errors.As(err, &sqliteErr) || sqliteErr.ExtendedCode != sqlite3.ErrConstraintForeignKey {
			t.Fatal(err)
		}
	}
	payload, err := os.ReadFile(filepath.Join("..", "..", "..", "contracts", "event.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO events(id,payload,received_at) VALUES (json_extract(?, '$.id'),?,1)", string(payload), string(payload)); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	var stored string
	if err := reopened.QueryRow("SELECT payload FROM events WHERE kind='open' AND lang='en' AND practice='en-train'").Scan(&stored); err != nil || stored != string(payload) {
		t.Fatal(stored, err)
	}
}
