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
	var valid bool
	err = db.QueryRowContext(ctx, `SELECT EXISTS (SELECT id,lang,lemma,gloss,reading FROM senses)
		AND NOT EXISTS (SELECT 1 FROM sqlite_schema
		    WHERE lower(name) IN ('goose_db_version','practices','events','outbox'))`).Scan(&valid)
	if err == nil && !valid {
		err = errors.New("expected a nonempty dictionary without study data")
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

//go:embed migrations
var migrations embed.FS

const baselineVersion = 14

func migrationProvider(db *sql.DB, dir string) (*goose.Provider, error) {
	files, err := fs.Sub(migrations, dir)
	if err != nil {
		return nil, err
	}
	return goose.NewProvider(goose.DialectSQLite3, db, files)
}

func migrate(ctx context.Context, db *sql.DB) error {
	provider, err := migrationProvider(db, "migrations")
	if err != nil {
		return err
	}
	current, latest, err := provider.GetVersions(ctx)
	if err != nil {
		return err
	}
	if current > latest {
		return fmt.Errorf("unsupported migration version %d (latest %d)", current, latest)
	}
	// Only databases that already started the pre-release sequence need
	// to finish it. New installs run the equivalent baseline in one step.
	if current > 0 && current < baselineVersion {
		legacy, err := migrationProvider(db, "migrations/legacy")
		if err != nil {
			return err
		}
		if _, err := legacy.UpTo(ctx, baselineVersion); err != nil {
			return fmt.Errorf("upgrade pre-release database: %w", err)
		}
	}
	_, err = provider.Up(ctx)
	return err
}
