package database

import (
	"fmt"
	"path/filepath"
	"testing"
)

func TestRestoreBeforeRelayBindingMigration(t *testing.T) {
	for _, version := range []int64{11, 14} {
		t.Run(fmt.Sprintf("v%d", version), func(t *testing.T) {
			testRestoreUnbound(t, version)
		})
	}
}

func testRestoreUnbound(t *testing.T, version int64) {
	ctx := t.Context()
	dir := t.TempDir()
	source := filepath.Join(dir, "old.sqlite")
	backup := filepath.Join(dir, "backup.sqlite")
	target := filepath.Join(dir, "restored.sqlite")
	old := legacyStore(t, source, version)
	if _, err := old.Exec("INSERT INTO events VALUES ('existing','{}',101)"); err != nil {
		t.Fatal(err)
	}
	if err := Backup(ctx, source, backup); err != nil {
		t.Fatal(err)
	}
	if err := Restore(ctx, backup, target); err != nil {
		t.Fatal(err)
	}
	var tables int
	if err := old.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name='relay_binding'").Scan(&tables); err != nil || tables != 0 {
		t.Fatalf("source migrated during backup: tables=%d err=%v", tables, err)
	}
	db, err := connect(target, "mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var events, bindings, pauses int
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM events WHERE id='existing'),
        (SELECT count(*) FROM relay_binding),
        (SELECT count(*) FROM generation_recovery WHERE singleton=1 AND resume_after IS NULL)`).
		Scan(&events, &bindings, &pauses); err != nil {
		t.Fatal(err)
	}
	if events != 1 || bindings != 0 || pauses != 1 {
		t.Fatalf("events=%d bindings=%d pauses=%d", events, bindings, pauses)
	}
}
