package database

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func migrationPractice(id, reply string) wire.Practice {
	return wire.Practice{ID: id, Lang: "en", Title: "기차", Situation: "역", Category: "여행·이동", CreatedAt: 1, Lines: []wire.Line{
		{Text: "Hurry up.", Translation: "서둘러.", Uses: []wire.Usage{{Start: 0, End: 5, Surface: "Hurry", Lemma: "hurry", Sense: "rush", Meaning: "서두르다"}}},
		{Mine: true, Text: reply, Translation: "그래.", Uses: []wire.Usage{}},
	}}
}

func TestLegacyReviewMigrationArchivesDraftAndPreservesLearner(t *testing.T) {
	ctx := t.Context()
	db := legacyStore(t, filepath.Join(t.TempDir(), "study.sqlite"), 11)
	if err := publication.Save(ctx, db, migrationPractice("existing", "OK.")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO events(id,payload,received_at) VALUES('event','{"kind":"lookup","lang":"en","at":1}',1)`); err != nil {
		t.Fatal(err)
	}
	if err := publication.AcquireGeneration(ctx, db, "ja", "old"); err != nil {
		t.Fatal(err)
	}
	const payload = `{"drafts":["legacy"]}`
	if err := publication.ReplaceReview(ctx, db, "ja", "old", "", payload); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO review_checkpoints VALUES('ja','editor',?, '{"accepted":true}')`, strings.Repeat("a", 64)); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	var archived string
	if err := db.QueryRowContext(ctx, `SELECT payload FROM archived_reviews WHERE lang='ja'`).Scan(&archived); err != nil || archived != payload {
		t.Fatalf("archive %q: %v", archived, err)
	}
	if got, err := publication.PendingReview(ctx, db, "ja"); err != nil || got != "" {
		t.Fatalf("pending %q: %v", got, err)
	}
	for _, tc := range []struct {
		query string
		want  int
	}{
		{`SELECT count(*) FROM sqlite_schema WHERE name='review_checkpoints'`, 0},
		{`SELECT count(*) FROM refill_leases`, 0},
		{`SELECT count(*) FROM practices WHERE id='existing'`, 1},
		{`SELECT count(*) FROM events WHERE id='event'`, 1},
	} {
		var got int
		if err := db.QueryRowContext(ctx, tc.query).Scan(&got); err != nil || got != tc.want {
			t.Fatalf("%s: %d %v", tc.query, got, err)
		}
	}
}

func TestReviewSnapshotAndMigration(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	source := filepath.Join(dir, "source.sqlite")
	db := legacyStore(t, source, 2)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	// Restoring an older backup must apply the new migration as well.
	oldBackup, oldRestore := filepath.Join(dir, "old-backup.sqlite"), filepath.Join(dir, "old-restored.sqlite")
	if err := Backup(ctx, source, oldBackup); err != nil {
		t.Fatal(err)
	}
	if err := Restore(ctx, oldBackup, oldRestore); err != nil {
		t.Fatal(err)
	}
	oldDB, err := Open(ctx, oldRestore)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := publication.PendingReview(ctx, oldDB, "en"); err != nil || got != "" {
		t.Fatalf("migrated pending %q: %v", got, err)
	}
	if err := oldDB.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = Open(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := publication.AcquireGeneration(ctx, db, "ja", "old"); err != nil {
		t.Fatal(err)
	}
	const day = "2027-01-03"
	if _, err := publication.StartDay(ctx, db, "ja", day, "old", []string{"{}", "{}", "{}"}); err != nil {
		t.Fatal(err)
	}
	const payload = `{"ID":"resume","day":"2027-01-03","slot":0,"Feedback":"日本語"}`
	if err := publication.ReplaceReview(ctx, db, "ja", "old", "", payload); err != nil {
		t.Fatal(err)
	}
	backup, restored := filepath.Join(dir, "backup.sqlite"), filepath.Join(dir, "restored.sqlite")
	if err := Backup(ctx, source, backup); err != nil {
		t.Fatal(err)
	}
	if err := Restore(ctx, backup, restored); err != nil {
		t.Fatal(err)
	}
	copyDB, err := Open(ctx, restored)
	if err != nil {
		t.Fatal(err)
	}
	defer copyDB.Close()
	if got, err := publication.PendingReview(ctx, copyDB, "ja"); err != nil || got != payload {
		t.Fatalf("restored pending %q: %v", got, err)
	}
	var owner string
	if err := copyDB.QueryRowContext(ctx, "SELECT owner FROM refill_leases WHERE lang='ja'").Scan(&owner); err != sql.ErrNoRows {
		t.Fatalf("restored lease %q: %v", owner, err)
	}
	if _, err := publication.FinishSlot(ctx, copyDB, "ja", day, "old", payload, 0, nil, "", ""); err == nil {
		t.Fatal("source lease survived restore")
	}
	if err := publication.AcquireGeneration(ctx, copyDB, "ja", "new"); err != nil {
		t.Fatal(err)
	}
	if _, err := publication.FinishSlot(ctx, copyDB, "ja", day, "new", payload, 0, nil, "", ""); err != nil {
		t.Fatal(err)
	}
	if got, err := publication.PendingReview(ctx, db, "ja"); err != nil || got != payload {
		t.Fatalf("source pending changed %q: %v", got, err)
	}
}
