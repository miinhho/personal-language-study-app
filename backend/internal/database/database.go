package database

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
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
	var id string
	if err := db.QueryRowContext(ctx, "SELECT id FROM senses LIMIT 1").Scan(&id); err != nil {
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

//go:embed *.sql
var migrations embed.FS

func studyLanguage(lang string) bool { return lang == "en" || lang == "ja" }

func migrate(ctx context.Context, db *sql.DB) error {
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, migrations)
	if err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return err
}
