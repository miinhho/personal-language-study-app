package database

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestStageHistoryStatsAndRetention(t *testing.T) {
	ctx := t.Context()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, payload := range []string{
		`[{"accepted":true},{"accepted":false},{"accepted":null}]`,
		`{"accepted":true}`, `broken`, strings.Repeat("한", maxStageBytes),
	} {
		if err := RecordStage(ctx, db, "en", "run", "editor", payload); err != nil {
			t.Fatal(err)
		}
	}
	if err := RecordStage(ctx, db, "ja", "run", "editor", `{"accepted":false}`); err != nil {
		t.Fatal(err)
	}
	stats, err := StageStats(ctx, db, "en")
	if err != nil || len(stats) != 1 || stats[0] != (StageStat{Stage: "editor", Outputs: 4, ValidJSON: 2, Accepted: 2, Rejected: 1, Truncated: 1}) {
		t.Fatalf("stats: %+v %v", stats, err)
	}
	if err := RecordStage(ctx, db, "en", "run", "published_scene", `{}`); err == nil {
		t.Fatal("scene recorded outside publication")
	}
	if err := RecordStage(ctx, db, "xx", "run", "editor", `{}`); err == nil {
		t.Fatal("invalid language accepted")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for i := 0; i < stageRetention+1; i++ {
		if err := recordStage(ctx, tx, "en", "run", "draft", `{}`); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	stats, err = StageStats(ctx, db, "en")
	if err != nil || len(stats) != 1 || stats[0].Stage != "draft" || stats[0].Outputs != stageRetention {
		t.Fatalf("retention: %+v %v", stats, err)
	}
	stats, err = StageStats(ctx, db, "ja")
	if err != nil || len(stats) != 1 || stats[0].Rejected != 1 {
		t.Fatalf("other language: %+v %v", stats, err)
	}
}

func TestPublishedScenesFollowCommittedPractices(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	source := filepath.Join(dir, "study.sqlite")
	db, err := Open(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if ok, err := ReserveGeneration(ctx, db, "en", "owner", 2); err != nil || !ok {
		t.Fatalf("reserve: %t %v", ok, err)
	}
	const pending = `[]`
	if err := StageReview(ctx, db, "en", "owner", pending); err != nil {
		t.Fatal(err)
	}
	a, duplicate, b := reviewPractice("a", "OK."), reviewPractice("dup", "OK."), reviewPractice("b", "Certainly.")
	accepted := []wire.Practice{a, duplicate, b}
	if _, err := FinishReviewWithScenes(ctx, db, "en", "owner", pending, accepted, 2, "run", map[string]string{"a": `{"goal":"first"}`}); err == nil {
		t.Fatal("missing scene must roll back publication")
	}
	if scenes, err := RecentScenes(ctx, db, "en"); err != nil || len(scenes) != 0 {
		t.Fatalf("rolled back scenes: %v %v", scenes, err)
	}
	n, err := FinishReviewWithScenes(ctx, db, "en", "owner", pending, accepted, 2, "run", map[string]string{
		"a": `{"goal":"first"}`, "dup": `{"goal":"duplicate"}`, "b": `{"goal":"second"}`,
	})
	if err != nil || n != 2 {
		t.Fatalf("publication: %d %v", n, err)
	}
	check := func(dbPath string) {
		t.Helper()
		copyDB, err := Open(ctx, dbPath)
		if err != nil {
			t.Fatal(err)
		}
		defer copyDB.Close()
		scenes, err := RecentScenes(ctx, copyDB, "en")
		if err != nil || len(scenes) != 2 || scenes[0] != `{"goal":"second"}` || scenes[1] != `{"goal":"first"}` {
			t.Fatalf("scenes: %v %v", scenes, err)
		}
	}
	backup, restored := filepath.Join(dir, "backup.sqlite"), filepath.Join(dir, "restored.sqlite")
	if err := Backup(ctx, source, backup); err != nil {
		t.Fatal(err)
	}
	if err := Restore(ctx, backup, restored); err != nil {
		t.Fatal(err)
	}
	check(restored)
}
