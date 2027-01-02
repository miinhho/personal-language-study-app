package database

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "github.com/mattn/go-sqlite3"
	"github.com/pressly/goose/v3"
)

// Open initializes a private local database and applies pending migrations.
func Open(ctx context.Context, path string) (*sql.DB, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
		return nil, err
	}
	// Enabling WAL writes to the database header. Verify ownership before
	// opening a writer or allowing Goose to create its version table.
	if err := checkStudyPath(ctx, absolute); err != nil {
		return nil, fmt.Errorf("invalid study database %q: %w", path, err)
	}
	db, err := connect(absolute, "_foreign_keys=on&_busy_timeout=5000&_journal_mode=WAL")
	if err != nil {
		return nil, err
	}
	if err := migrate(ctx, db); err != nil {
		db.Close()
		return nil, fmt.Errorf("initialize database: %w", err)
	}
	return db, nil
}

// OpenReadOnly reads a live study database without initialization or migrations.
func OpenReadOnly(ctx context.Context, path string) (*sql.DB, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	db, err := connect(absolute, "mode=ro&_query_only=on&_busy_timeout=5000")
	if err != nil {
		return nil, err
	}
	if err := studySchema(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func checkStudyPath(ctx context.Context, path string) error {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("expected a regular file")
	}
	db, err := connect(path, "mode=ro&_busy_timeout=5000")
	if err != nil {
		return err
	}
	defer db.Close()
	var objects int
	var gooseOnly bool
	if err := db.QueryRowContext(ctx, `SELECT count(*), count(*)=1 AND min(name)='goose_db_version'
		FROM sqlite_schema WHERE name NOT GLOB 'sqlite_*'`).Scan(&objects, &gooseOnly); err != nil || objects == 0 {
		return err
	}
	// Goose commits the initial marker before applying the baseline. A first
	// launch interrupted between those commits still has no application data.
	if gooseOnly {
		var initial bool
		if err := db.QueryRowContext(ctx, `SELECT count(*)=1 AND min(version_id)=0 AND min(is_applied)=1
			FROM goose_db_version`).Scan(&initial); err != nil || initial {
			return err
		}
	}
	return studySchema(ctx, db)
}

func rejectDictionary(ctx context.Context, db *sql.DB) error {
	var found bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE name='senses' COLLATE NOCASE)").Scan(&found); err != nil {
		return err
	}
	if found {
		return errors.New("dictionary tables found in study database, keep -db and -lexicon separate")
	}
	return nil
}

// OpenLexicon never creates a database for a misspelled pipeline output path.
func OpenLexicon(ctx context.Context, path string) (*sql.DB, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	db, err := connect(absolute, "mode=ro&_query_only=on")
	if err != nil {
		return nil, err
	}
	// Compile the columns the readers use once. No scan or vector load is
	// needed, and an incomplete build cannot silently disable validation.
	schema, err := db.PrepareContext(ctx, `SELECT
        s.id,s.public_id,s.lang,s.lemma,s.gloss,s.reading,f.lemma,f.reading,f.sense,f.ordinal,
        h.sense,h.part_of_speech,h.register_note,h.synset_example,
        r.source,r.target,r.kind,r.score_scaled,k.id,k.name,e.sense,e.vector
        FROM senses s, forms f, usage_hints h, relations r, relation_kinds k, embeddings e LIMIT 0`)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("open lexicon %q: check the path and rebuild incomplete dictionaries: %w", path, err)
	}
	schema.Close()
	var valid bool
	err = db.QueryRowContext(ctx, `SELECT (SELECT user_version FROM pragma_user_version)=3 AND EXISTS (SELECT 1 FROM senses)
		AND NOT EXISTS (SELECT 1 FROM sqlite_schema
		    WHERE lower(name) IN ('goose_db_version','practices','events','outbox'))`).Scan(&valid)
	if err == nil && !valid {
		err = errors.New("expected a nonempty schema v3 dictionary without study data")
	}
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("open lexicon %q: %w", path, err)
	}
	return db, nil
}

func connect(absolute, query string) (*sql.DB, error) {
	name := filepath.ToSlash(absolute)
	if !strings.HasPrefix(name, "/") {
		name = "/" + name
	}
	uri := url.URL{Scheme: "file", Path: name, RawQuery: query}
	db, err := sql.Open("sqlite3", uri.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

//go:embed migrations/*.sql
var migrations embed.FS

func migrationProvider(db *sql.DB) (*goose.Provider, error) {
	files, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return nil, err
	}
	return goose.NewProvider(goose.DialectSQLite3, db, files)
}

func migrate(ctx context.Context, db *sql.DB) error {
	provider, err := migrationProvider(db)
	if err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return err
}
