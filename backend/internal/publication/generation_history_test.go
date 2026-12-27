package publication

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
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
	const day = "2027-01-03"
	policyEvent(t, db, "settings", "2027-01-02", 1, 2, 10)
	for i, attempt := range []struct {
		id, reply string
		slot      int
		accepted  bool
	}{{"a", "OK.", 0, true}, {"dup", "OK.", 1, false}, {"b", "Certainly.", 1, true}} {
		if err := AcquireGeneration(ctx, db, "en", "owner"); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if _, err := StartDay(ctx, db, "en", day, "owner", []string{"{}", "{}"}); err != nil {
				t.Fatal(err)
			}
		}
		pending := fmt.Sprintf(`{"day":%q,"slot":%d,"ID":%q}`, day, attempt.slot, attempt.id)
		if err := ReplaceReview(ctx, db, "en", "owner", "", pending); err != nil {
			t.Fatal(err)
		}
		p := reviewPractice(attempt.id, attempt.reply)
		p.Situation = attempt.id
		scene := fmt.Sprintf(`{"practiceId":%q,"publishedSituation":%q}`, p.ID, p.Situation)
		published, err := FinishSlot(ctx, db, "en", day, "owner", pending, attempt.slot, &p, scene, "", slotClock(day))
		if err != nil || published != attempt.accepted {
			t.Fatalf("publication %s: %v %v", p.ID, published, err)
		}
	}
	var situations int
	if err := db.QueryRow("SELECT count(*) FROM situations").Scan(&situations); err != nil || situations != 2 {
		t.Fatal("duplicate created a situation", situations, err)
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
		var ids string
		if err := copyDB.QueryRow(`SELECT group_concat(json_extract(payload,'$.practiceId'),',' ORDER BY practice)
              FROM practice_tasks WHERE practice=json_extract(payload,'$.publishedSituation')`).Scan(&ids); err != nil || ids != "a,b" {
			t.Fatalf("restored published tasks: %q %v", ids, err)
		}
		if plan, err := DailyPlan(ctx, copyDB, "en", day); err != nil || plan.Published != 2 {
			t.Fatalf("restored daily plan: %+v %v", plan, err)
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
