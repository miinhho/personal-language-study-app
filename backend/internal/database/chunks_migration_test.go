package database

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestNestedChunksMigrationPreservesExistingSelections(t *testing.T) {
	ctx := t.Context()
	db := legacyStore(t, filepath.Join(t.TempDir(), "study.sqlite"), 8)
	raw, err := os.ReadFile("../../../contracts/practice-chunks.json")
	if err != nil {
		t.Fatal(err)
	}
	var p wire.Practice
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	p.Lines[0].Chunks = p.Lines[0].Chunks[:1]
	if err := publication.Save(ctx, db, p); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	var sense string
	if err := db.QueryRowContext(ctx, `SELECT sense FROM chunks WHERE practice=?`, p.ID).Scan(&sense); err != nil || sense != p.Lines[0].Chunks[0].Sense {
		t.Fatalf("migrated chunk: %q %v", sense, err)
	}
}
