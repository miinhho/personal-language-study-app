package database

import (
	"context"
	"path/filepath"
	"testing"
)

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
