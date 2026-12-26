package database

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
	"github.com/pressly/goose/v3"
)

func reviewPractice(id, reply string) wire.Practice {
	return wire.Practice{ID: id, Lang: "en", Title: "기차", Situation: "역", Category: "여행·이동", CreatedAt: 1, Lines: []wire.Line{
		{Text: "Hurry up.", Translation: "서둘러.", Uses: []wire.Usage{{Start: 0, End: 5, Surface: "Hurry", Lemma: "hurry", Sense: "rush", Meaning: "서두르다"}}},
		{Mine: true, Text: reply, Translation: "그래.", Uses: []wire.Usage{}},
	}}
}

func TestReviewCheckpointLeaseAndCascade(t *testing.T) {
	ctx := t.Context()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if ok, err := ReserveGeneration(ctx, db, "en", "owner", 1); err != nil || !ok {
		t.Fatalf("reserve: %v %v", ok, err)
	}
	const payload = `{"group":1}`
	const response = `[{"accepted":true}]`
	digest := strings.Repeat("a", 64)
	if err := StageReview(ctx, db, "en", "owner", payload); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ owner, payload string }{{"other", payload}, {"owner", `{"group":2}`}} {
		if err := SaveReviewCheckpoint(ctx, db, "en", tc.owner, tc.payload, "editor", digest, response); err == nil {
			t.Fatal("saved checkpoint without matching lease and group")
		}
	}
	if err := SaveReviewCheckpoint(ctx, db, "en", "owner", payload, "editor", digest, response); err != nil {
		t.Fatal(err)
	}
	if got, err := ReviewCheckpoint(ctx, db, "en", "owner", payload, "editor", digest); err != nil || got != response {
		t.Fatalf("checkpoint: %q %v", got, err)
	}
	if got, err := ReviewCheckpoint(ctx, db, "en", "owner", payload, "editor", strings.Repeat("b", 64)); err != nil || got != "" {
		t.Fatalf("mismatched checkpoint: %q %v", got, err)
	}
	for _, stage := range []string{"lexical", "approved", "coverage", "annotations", "listener", "annotation_review"} {
		if err := SaveReviewCheckpoint(ctx, db, "en", "owner", payload, stage, digest, response); err != nil {
			t.Fatalf("save %s: %v", stage, err)
		}
	}
	for _, stage := range []string{"editor", "lexical", "approved", "coverage", "annotations", "listener", "annotation_review"} {
		if got, err := ReviewCheckpoint(ctx, db, "en", "owner", payload, stage, digest); err != nil || got != response {
			t.Fatalf("independent %s checkpoint: %q %v", stage, got, err)
		}
	}
	if err := SaveReviewCheckpoint(ctx, db, "en", "owner", payload, "unknown", digest, response); err == nil {
		t.Fatal("unknown stage accepted")
	}
	if err := SaveReviewCheckpoint(ctx, db, "en", "owner", payload, "coverage", digest, "invalid"); err == nil {
		t.Fatal("invalid JSON accepted")
	}
	if _, err := FinishReview(ctx, db, "en", "owner", payload, nil, 1); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM review_checkpoints").Scan(&n); err != nil || n != 0 {
		t.Fatalf("checkpoint cascade: %d %v", n, err)
	}
}

func TestAnnotationCheckpointMigrationPreservesExistingReview(t *testing.T) {
	ctx := t.Context()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, migrations)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := provider.Down(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if ok, err := ReserveGeneration(ctx, db, "en", "owner", 1); err != nil || !ok {
		t.Fatal(ok, err)
	}
	const payload, response = `{"group":1}`, `[{"accepted":true}]`
	digest := strings.Repeat("a", 64)
	if err := StageReview(ctx, db, "en", "owner", payload); err != nil {
		t.Fatal(err)
	}
	if err := SaveReviewCheckpoint(ctx, db, "en", "owner", payload, "editor", digest, response); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	if got, err := ReviewCheckpoint(ctx, db, "en", "owner", payload, "editor", digest); err != nil || got != response {
		t.Fatal(got, err)
	}
	if err := SaveReviewCheckpoint(ctx, db, "en", "owner", payload, "annotations", digest, response); err != nil {
		t.Fatal(err)
	}
}

func TestListenerCheckpointMigrationPreservesAnnotation(t *testing.T) {
	ctx := t.Context()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, migrations)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Down(ctx); err != nil {
		t.Fatal(err)
	}
	if ok, err := ReserveGeneration(ctx, db, "ja", "owner", 1); err != nil || !ok {
		t.Fatal(ok, err)
	}
	const payload, response = `{"group":1}`, `[{"accepted":true}]`
	digest := strings.Repeat("a", 64)
	if err := StageReview(ctx, db, "ja", "owner", payload); err != nil {
		t.Fatal(err)
	}
	if err := SaveReviewCheckpoint(ctx, db, "ja", "owner", payload, "annotations", digest, response); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	if got, err := ReviewCheckpoint(ctx, db, "ja", "owner", payload, "annotations", digest); err != nil || got != response {
		t.Fatalf("preserved annotation: %q %v", got, err)
	}
	if err := SaveReviewCheckpoint(ctx, db, "ja", "owner", payload, "listener", digest, response); err != nil {
		t.Fatal(err)
	}
	if err := SaveReviewCheckpoint(ctx, db, "ja", "owner", payload, "annotation_review", digest, response); err != nil {
		t.Fatal(err)
	}
}

func TestPendingReviewAtomicCompletion(t *testing.T) {
	ctx := t.Context()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	checkPending := func(want string) {
		t.Helper()
		if got, err := PendingReview(ctx, db, "en"); err != nil || got != want {
			t.Fatalf("pending %q, want %q: %v", got, want, err)
		}
	}
	count := func(table string, want int) {
		t.Helper()
		var got int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&got); err != nil || got != want {
			t.Fatalf("%s: %d, want %d: %v", table, got, want, err)
		}
	}
	reserve := func(owner string) {
		t.Helper()
		if ok, err := ReserveGeneration(ctx, db, "en", owner, 3); err != nil || !ok {
			t.Fatalf("reserve: %v %v", ok, err)
		}
	}
	const payload = `{"drafts":[1,2,3]}`
	checkPending("")
	if err := StageReview(ctx, db, "en", "owner", payload); err == nil {
		t.Fatal("staged without a lease")
	}
	reserve("owner")
	if err := StageReview(ctx, db, "en", "other", payload); err == nil {
		t.Fatal("staged with wrong owner")
	}
	if err := StageReview(ctx, db, "en", "owner", "invalid"); err == nil {
		t.Fatal("staged invalid JSON")
	}
	if err := StageReview(ctx, db, "en", "owner", payload); err != nil {
		t.Fatal(err)
	}
	if err := StageReview(ctx, db, "en", "owner", `{"other":true}`); err == nil {
		t.Fatal("overwrote pending review")
	}
	checkPending(payload)
	if _, err := FinishReview(ctx, db, "en", "other", payload, nil, 3); err == nil {
		t.Fatal("finished with wrong owner")
	}
	if _, err := FinishReview(ctx, db, "en", "owner", `{"drafts":[1,2,3]} `, nil, 3); err == nil {
		t.Fatal("finished with a different payload")
	}
	first, second := reviewPractice("a", "OK."), reviewPractice("b", "Certainly.")
	invalid := second
	invalid.Title = ""
	if _, err := FinishReview(ctx, db, "en", "owner", payload, []wire.Practice{first, invalid}, 3); err == nil {
		t.Fatal("finished invalid batch")
	}
	checkPending(payload)
	count("practices", 0)
	count("outbox", 0)
	count("refill_leases", 1)
	// A smaller current target must cap publication even after a long review.
	n, err := FinishReview(ctx, db, "en", "owner", payload, []wire.Practice{first, second}, 1)
	if err != nil || n != 1 {
		t.Fatalf("finish: %d %v", n, err)
	}
	checkPending("")
	count("practices", 1)
	count("outbox", 1)
	count("refill_leases", 0)
	if _, err := FinishReview(ctx, db, "en", "owner", payload, nil, 3); err == nil {
		t.Fatal("finished twice")
	}
	reserve("next")
	if err := StageReview(ctx, db, "en", "next", `[]`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE refill_leases SET expires_at=? WHERE lang='en'", time.Now().Add(-time.Second).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if _, err := FinishReview(ctx, db, "en", "next", `[]`, nil, 3); err == nil {
		t.Fatal("finished expired lease")
	}
	checkPending(`[]`)
	reserve("resumed")
	if n, err := FinishReview(ctx, db, "en", "resumed", `[]`, nil, 3); err != nil || n != 0 {
		t.Fatalf("reject all: %d %v", n, err)
	}
	checkPending("")
	count("refill_leases", 0)
}

func TestReviewSnapshotAndMigration(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	source := filepath.Join(dir, "source.sqlite")
	db, err := Open(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a version 2 database and let Open apply migration 3.
	if _, err := db.ExecContext(ctx, `DROP TABLE chunks; DROP TABLE practice_tasks; DROP TABLE review_checkpoints; DROP TABLE generation_history; DROP TABLE daily_call_budget; DROP TABLE maintenance_state;
        DROP TABLE pending_reviews; DELETE FROM goose_db_version WHERE version_id>=3`); err != nil {
		t.Fatal(err)
	}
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
	if got, err := PendingReview(ctx, oldDB, "en"); err != nil || got != "" {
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
	if ok, err := ReserveGeneration(ctx, db, "ja", "old", 2); err != nil || !ok {
		t.Fatalf("reserve: %v %v", ok, err)
	}
	const payload = `{"drafts":["日本語"]}`
	if err := StageReview(ctx, db, "ja", "old", payload); err != nil {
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
	if got, err := PendingReview(ctx, copyDB, "ja"); err != nil || got != payload {
		t.Fatalf("restored pending %q: %v", got, err)
	}
	var owner string
	if err := copyDB.QueryRowContext(ctx, "SELECT owner FROM refill_leases WHERE lang='ja'").Scan(&owner); err != sql.ErrNoRows {
		t.Fatalf("restored lease %q: %v", owner, err)
	}
	if _, err := FinishReview(ctx, copyDB, "ja", "old", payload, nil, 2); err == nil {
		t.Fatal("source lease survived restore")
	}
	if ok, err := ReserveGeneration(ctx, copyDB, "ja", "new", 2); err != nil || !ok {
		t.Fatalf("new lease: %v %v", ok, err)
	}
	if _, err := FinishReview(ctx, copyDB, "ja", "new", payload, nil, 2); err != nil {
		t.Fatal(err)
	}
	if got, err := PendingReview(ctx, db, "ja"); err != nil || got != payload {
		t.Fatalf("source pending changed %q: %v", got, err)
	}
}

func TestRewriteQueuePublicationAndReplacementAreAtomic(t *testing.T) {
	ctx := t.Context()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const first, queue, next = `{"draft":1}`, `{"rewrite":1}`, `{"draft":2}`
	reserve := func() {
		if ok, err := ReserveGeneration(ctx, db, "en", "writer", 2); err != nil || !ok {
			t.Fatal(ok, err)
		}
	}
	check := func(want string) {
		if got, err := PendingReview(ctx, db, "en"); err != nil || want != got {
			t.Fatal(want, got, err)
		}
	}
	reserve()
	if err := StageReview(ctx, db, "en", "writer", first); err != nil {
		t.Fatal(err)
	}
	accepted := []wire.Practice{reviewPractice("a", "OK.")}
	if _, err := FinishReviewAndStage(ctx, db, "en", "writer", first, accepted, 2, "run", nil, queue); err == nil {
		t.Fatal("missing scene committed")
	}
	check(first)
	if n, err := Unread(ctx, db, "en"); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if _, err := FinishReviewAndStage(ctx, db, "en", "writer", first, accepted, 2, "run", map[string]string{"a": `{"goal":"first","practiceId":"a"}`}, queue); err != nil {
		t.Fatal(err)
	}
	check(queue)
	reserve()
	if err := ReplaceReview(ctx, db, "en", "other", queue, next); err == nil {
		t.Fatal("replaced without lease")
	}
	if err := ReplaceReview(ctx, db, "en", "writer", first, next); err == nil {
		t.Fatal("replaced stale queue")
	}
	check(queue)
	if err := ReplaceReview(ctx, db, "en", "writer", queue, next); err != nil {
		t.Fatal(err)
	}
	check(next)
	if _, err := FinishReviewAndStage(ctx, db, "en", "writer", next, nil, 1, "next", nil, queue); err != nil {
		t.Fatal(err)
	}
	check("")
}
