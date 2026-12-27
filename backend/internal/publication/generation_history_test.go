package publication

import (
	"fmt"
	"path/filepath"
	"slices"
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
		`{"decision":"approve"}`,
		`{"invalidResponse":"broken"}`, `broken`,
		`{"decision":"correct","reason":"번역","draft":{"title":"` + strings.Repeat("한", MaxStageBytes) + `"}}`,
	} {
		if err := RecordStage(ctx, db, "en", "run", "reviewer", payload); err != nil {
			t.Fatal(err)
		}
	}
	if err := RecordStage(ctx, db, "ja", "run", "reviewer", `{"decision":"reject"}`); err != nil {
		t.Fatal(err)
	}
	stats, err := StageStats(ctx, db, "en")
	if err != nil || len(stats) != 1 || stats[0] != (StageStat{Stage: "reviewer", Outputs: 4, ValidJSON: 2, Accepted: 1, InvalidResponses: 1, Truncated: 1}) {
		t.Fatalf("stats: %+v %v", stats, err)
	}
	if err := RecordStage(ctx, db, "en", "run", "published_scene", `{}`); err == nil {
		t.Fatal("scene recorded outside publication")
	}
	if err := RecordStage(ctx, db, "xx", "run", "reviewer", `{}`); err == nil {
		t.Fatal("invalid language accepted")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for i := 0; i < stageRetention+1; i++ {
		if err := recordStage(ctx, tx, "en", "run", "producer", `{}`); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	stats, err = StageStats(ctx, db, "en")
	if err != nil || len(stats) != 1 || stats[0].Stage != "producer" || stats[0].Outputs != stageRetention {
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
		published, err := FinishSlot(ctx, db, "en", day, "owner", pending, attempt.slot, &p, scene, `{"retryReason":"duplicate"}`, slotClock(day))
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
		if err := copyDB.QueryRow(`SELECT group_concat(json_extract(payload,'$.practiceId'),',' ORDER BY run_id)
              FROM generation_history WHERE stage='published_scene' AND run_id=json_extract(payload,'$.publishedSituation')`).Scan(&ids); err != nil || ids != "a,b" {
			t.Fatalf("restored published scenes: %q %v", ids, err)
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

func TestReviewDecisionsStaySeparateFromPublication(t *testing.T) {
	ctx, db := t.Context(), openDailyStore(t)
	for _, row := range []struct{ stage, body string }{
		{"producer", `{"lines":[],"decision":"approve"}`},
		{"reviewer", `{"decision":"approve"}`},
		{"reviewer", `{"decision":"reject","reason":"대화 흐름"}`},
		{"reviewer", `{"decision":"correct","reason":"번역","draft":{"title":"수정본"}}`},
		{"reviewer", `{"invalidResponse":"not JSON"}`},
	} {
		if err := RecordStage(ctx, db, "en", "run", row.stage, row.body); err != nil {
			t.Fatal(err)
		}
	}
	stats, err := StageStats(ctx, db, "en")
	want := []StageStat{
		{Stage: "producer", Outputs: 1, ValidJSON: 1},
		{Stage: "reviewer", Outputs: 4, ValidJSON: 4, Accepted: 1, Rejected: 1, Corrected: 1, InvalidResponses: 1},
	}
	if err != nil || !slices.Equal(stats, want) {
		t.Fatal(stats, err)
	}
	var title string
	if err := db.QueryRowContext(ctx, `SELECT json_extract(payload,'$.draft.title') FROM generation_history
        WHERE stage='reviewer' AND json_extract(payload,'$.decision')='correct'`).Scan(&title); err != nil || title != "수정본" {
		t.Fatalf("corrected draft missing from history: %q %v", title, err)
	}
}
