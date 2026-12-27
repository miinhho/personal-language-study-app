package publication

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestStageHistoryStatsAndRetention(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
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
	db, err := database.Open(ctx, source)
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
	if _, err := FinishReviewWithScenes(ctx, db, "en", "owner", pending, accepted, 2, "run", map[string]string{"a": `{"goal":"first","practiceId":"a"}`}); err == nil {
		t.Fatal("missing scene must roll back publication")
	}
	if scenes, err := RecentScenes(ctx, db, "en"); err != nil || len(scenes) != 0 {
		t.Fatalf("rolled back scenes: %v %v", scenes, err)
	}
	published, err := FinishReviewWithScenes(ctx, db, "en", "owner", pending, accepted, 2, "run", map[string]string{
		"a": `{"goal":"first","practiceId":"a"}`, "dup": `{"goal":"duplicate","practiceId":"dup"}`, "b": `{"goal":"second","practiceId":"b"}`,
	})
	if err != nil || len(published) != 2 || published[0].ID != "a" || published[1].ID != "b" {
		t.Fatalf("publication: %v %v", published, err)
	}
	// Repeated and orphan scene references must not inflate published practices.
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, scene := range []string{`{"practiceId":"a"}`, `{"practiceId":"missing"}`} {
		if err := recordStage(ctx, tx, "en", "run", "published_scene", scene); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	stats, err := StageStats(ctx, db, "en")
	if err != nil || len(stats) != 1 || stats[0].Outputs != 4 || stats[0].PublishedPractices != 2 {
		t.Fatalf("published statistics: %+v %v", stats, err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM generation_history WHERE stage='published_scene' AND payload IN ('{"practiceId":"a"}','{"practiceId":"missing"}')`); err != nil {
		t.Fatal(err)
	}
	check := func(dbPath string) {
		t.Helper()
		copyDB, err := database.Open(ctx, dbPath)
		if err != nil {
			t.Fatal(err)
		}
		defer copyDB.Close()
		scenes, err := RecentScenes(ctx, copyDB, "en")
		if err != nil || len(scenes) != 2 || scenes[0] != `{"goal":"second","practiceId":"b"}` || scenes[1] != `{"goal":"first","practiceId":"a"}` {
			t.Fatalf("scenes: %v %v", scenes, err)
		}
	}
	backup, restored := filepath.Join(dir, "backup.sqlite"), filepath.Join(dir, "restored.sqlite")
	if err := database.Backup(ctx, source, backup); err != nil {
		t.Fatal(err)
	}
	if err := database.Restore(ctx, backup, restored); err != nil {
		t.Fatal(err)
	}
	check(restored)
}

func TestGenerationEfficiencyStats(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, row := range []struct{ stage, payload string }{
		{"draft", `{"lines":[]}`}, {"draft", `[{"lines":[]},{"lines":[]},null]`},
		{"draft", `broken`}, {"draft", strings.Repeat("x", maxStageBytes+1)},
		{"selection", `{"requestedCount":3,"readyCount":2}`},
		{"selection", `{"requestedCount":2,"readyCount":0}`},
		{"selection", `{"requestedCount":2}`}, {"selection", `{"requestedCount":1,"readyCount":2}`},
	} {
		if err := RecordStage(ctx, db, "en", "run", row.stage, row.payload); err != nil {
			t.Fatal(err)
		}
	}
	stats, err := StageStats(ctx, db, "en")
	if err != nil || len(stats) != 2 {
		t.Fatalf("stats: %+v %v", stats, err)
	}
	if s := stats[0]; s.Stage != "draft" || s.Outputs != 4 || s.DraftItems != 3 || s.DraftCountMissing != 3 || s.Truncated != 1 {
		t.Fatalf("draft stats: %+v", s)
	}
	if s := stats[1]; s.Stage != "selection" || s.RequestedCount != 5 || s.ReadyCount != 2 || s.SelectionCountMissing != 2 {
		t.Fatalf("selection stats: %+v", s)
	}
}

func TestLexicalStatsAcrossReviewFormats(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, raw := range []string{
		`[{"accepted":true},{"accepted":false}]`,
		`[{"decision":"ok"},{"decision":"교정: 번역"},{"decision":"다른 의미"}]`,
		`[{"decision":"ok","accepted":false},{"decision":" "},{"decision":null}]`,
	} {
		if err := RecordStage(ctx, db, "ja", "run", "lexical", raw); err != nil {
			t.Fatal(err)
		}
	}
	stats, err := StageStats(ctx, db, "ja")
	if err != nil || len(stats) != 1 || stats[0].Accepted != 2 || stats[0].Rejected != 3 {
		t.Fatal(stats, err)
	}
}

func TestProducerReviewerStats(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, row := range []struct{ stage, payload string }{
		{"producer", `{"lines":[]}`}, {"producer", `invalid`},
		{"reviewer", `{"decision":"approve","feedback":"ok"}`},
		{"reviewer", `{"decision":"revise","feedback":"fix"}`},
		{"reviewer", `{"decision":"reject","feedback":"bad"}`},
		{"reviewer", `{"decision":"unknown","accepted":true}`},
	} {
		if err := RecordStage(ctx, db, "en", "run", row.stage, row.payload); err != nil {
			t.Fatal(err)
		}
	}
	stats, err := StageStats(ctx, db, "en")
	if err != nil || len(stats) != 2 || stats[0].DraftItems != 1 || stats[0].DraftCountMissing != 1 || stats[1].Accepted != 1 || stats[1].Rejected != 1 || stats[1].RevisionRequests != 1 {
		t.Fatal(stats, err)
	}
}
