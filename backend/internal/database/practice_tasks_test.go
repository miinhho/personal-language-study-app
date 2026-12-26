package database

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
)

func TestPracticeTaskMigrationAndLookup(t *testing.T) {
	ctx := t.Context()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for i := range 4 {
		p := reviewPractice(fmt.Sprint(i), fmt.Sprintf("Reply %d.", i))
		p.CreatedAt = int64(i + 1)
		if err := Save(ctx, db, p); err != nil {
			t.Fatal(err)
		}
	}
	// Recreate a v6 database with a bounded log containing duplicate,
	// foreign-language and orphan references.
	if _, err := db.ExecContext(ctx, `DROP TABLE archived_reviews; DROP TABLE chunks; DROP TABLE practice_tasks;
        CREATE TABLE review_checkpoints (
            lang TEXT NOT NULL REFERENCES pending_reviews(lang) ON DELETE CASCADE,
            stage TEXT NOT NULL CHECK (stage IN ('editor','lexical')),
            digest TEXT NOT NULL CHECK (length(digest)=64),
            response TEXT NOT NULL CHECK (json_valid(response)), PRIMARY KEY(lang,stage)
        ); DELETE FROM goose_db_version WHERE version_id>=7`); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []struct{ lang, payload string }{
		{"en", `{"practiceId":"0","goal":"old"}`}, {"en", `{"practiceId":"0","goal":"new"}`},
		{"en", `{"practiceId":"1"}`}, {"ja", `{"practiceId":"2"}`}, {"en", `{"practiceId":"missing"}`},
	} {
		if err := recordStage(ctx, tx, entry.lang, "run", "published_scene", entry.payload); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	got, err := TasksForSense(ctx, db, "en", "rush")
	if err != nil || len(got) != 2 || got[0] != `{"practiceId":"1"}` || got[1] != `{"practiceId":"0","goal":"new"}` {
		t.Fatalf("backfilled tasks: %v %v", got, err)
	}
	if got, err := TasksForSense(ctx, db, "ja", "rush"); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	if _, err := TasksForSense(ctx, db, "bad", "rush"); err == nil {
		t.Fatal("invalid language accepted")
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM generation_history; INSERT INTO practice_tasks VALUES ('2','{"practiceId":"2"}'),('3','{"practiceId":"3"}')`); err != nil {
		t.Fatal(err)
	}
	got, err = TasksForSense(ctx, db, "en", "rush")
	if err != nil || len(got) != 3 || got[0] != `{"practiceId":"3"}` || got[2] != `{"practiceId":"1"}` {
		t.Fatalf("permanent bounded tasks: %v %v", got, err)
	}
	if got, err := TasksForSense(ctx, db, "en", "absent"); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}

func TestTasksForSensePrioritizesCollectionAndViewedContexts(t *testing.T) {
	ctx := t.Context()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for i := range 6 {
		id := fmt.Sprint(i)
		p := reviewPractice(id, "Reply "+id)
		p.CreatedAt = int64(i + 1)
		if err := Save(ctx, db, p); err != nil {
			t.Fatal(err)
		}
		payload := fmt.Sprintf(`{"practiceId":"%s"}`, id)
		if _, err := db.ExecContext(ctx, `INSERT INTO practice_tasks VALUES (?,?)`, id, payload); err != nil {
			t.Fatal(err)
		}
	}
	for _, event := range []struct{ id, practice, payload string }{
		{"collect", "0", `{"kind":"collect","lang":"en","practiceId":"0","at":1,"source":{"usage":{"sense":"rush"}}}`},
		{"open1", "1", `{"kind":"open","lang":"en","practiceId":"1","at":2}`},
		{"open2", "2", `{"kind":"open","lang":"en","practiceId":"2","at":3}`},
		{"other", "1", `{"kind":"collect","lang":"en","practiceId":"1","at":4,"source":{"usage":{"sense":"other"}}}`},
	} {
		if _, err := db.ExecContext(ctx, `INSERT INTO events(id,payload,received_at) VALUES (?,?,1)`, event.id, event.payload); err != nil {
			t.Fatal(err)
		}
	}
	got, err := TasksForSense(ctx, db, "en", "rush")
	want := []string{`{"practiceId":"0"}`, `{"practiceId":"1"}`, `{"practiceId":"2"}`}
	if err != nil || len(got) != len(want) {
		t.Fatalf("tasks: %v %v", got, err)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("tasks: %v, want %v", got, want)
		}
	}
}

func TestTaskCoverageIncludesUnreadAndRecentDistinctPractices(t *testing.T) {
	ctx := t.Context()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for i := range 30 {
		id := fmt.Sprint(i)
		p := reviewPractice(id, "Reply "+id)
		p.CreatedAt = int64(i + 1)
		if err := Save(ctx, db, p); err != nil {
			t.Fatal(err)
		}
		// One legacy practice has no task; both unread practices share an act.
		if i != 27 {
			act := "act" + id
			if i >= 28 {
				act = "unread"
			}
			payload, _ := json.Marshal(map[string]any{"practiceId": id, "performed": map[string]string{"act": act}})
			if _, err := db.ExecContext(ctx, `INSERT INTO practice_tasks VALUES (?,?)`, id, string(payload)); err != nil {
				t.Fatal(err)
			}
		}
		if i < 28 {
			payload := fmt.Sprintf(`{"kind":"open","lang":"en","practiceId":"%s","at":%d}`, id, i+1)
			if _, err := db.ExecContext(ctx, `INSERT INTO events(id,payload,received_at) VALUES (?,?,1)`, "open"+id, payload); err != nil {
				t.Fatal(err)
			}
		}
	}
	for i := range 30 {
		payload := fmt.Sprintf(`{"kind":"repeat","lang":"en","practiceId":"0","at":%d,"progress":{"firstAt":1,"lastAt":%d}}`, 1000+i, 1000+i)
		if _, err := db.ExecContext(ctx, `INSERT INTO events(id,payload,received_at) VALUES (?,?,1)`, fmt.Sprint("repeat", i), payload); err != nil {
			t.Fatal(err)
		}
	}
	got, err := TaskCoverage(ctx, db, "en")
	if err != nil || len(got) != 25 {
		t.Fatalf("coverage: %v %v", got, err)
	}
	if got[0] != "act0" || got[1] != "unread" || got[2] != "unread" || got[3] != "act26" || got[len(got)-1] != "act5" {
		t.Fatalf("coverage order: %v", got)
	}
	if got, err := TaskCoverage(ctx, db, "ja"); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	if _, err := TaskCoverage(ctx, db, "bad"); err == nil {
		t.Fatal("invalid language accepted")
	}
}

func TestFocusSensesIgnoreIncidentalAnnotations(t *testing.T) {
	ctx := t.Context()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p := reviewPractice("a", "Certainly.")
	if err := Save(ctx, db, p); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO practice_tasks VALUES ('a','{"practiceId":"a","sense":"rush","focusSenses":["rush"]}')`); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		h, err := HistoryForGeneration(ctx, db, "en", 10)
		if err != nil || len(h.StockSenses) != 1 || !h.StockSenses["rush"] || len(h.StockLemmas) != 1 || h.StockLemmas[0] != "hurry" {
			t.Fatalf("focus stock: %+v %v", h, err)
		}
	}
	check()
	// An incidental annotation in the same unread dialogue must not reserve it.
	if _, err := db.ExecContext(ctx, `INSERT INTO usages VALUES ('a',1,0,9,'Certainly','certainly','incidental','물론')`); err != nil {
		t.Fatal(err)
	}
	check()
	// Legacy tasks without a focus list still reserve all annotations.
	if _, err := db.ExecContext(ctx, `UPDATE practice_tasks SET payload='{"practiceId":"a","sense":"rush"}' WHERE practice='a'`); err != nil {
		t.Fatal(err)
	}
	h, err := HistoryForGeneration(ctx, db, "en", 10)
	if err != nil || !h.StockSenses["incidental"] {
		t.Fatal(h.StockSenses, err)
	}
}

func TestReviewDemandRequiresAssignedSenseAndLearnerTurn(t *testing.T) {
	ctx := t.Context()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p := reviewPractice("a", "Certainly.")
	p.Lines[0].Mine = true
	p.Lines[1].Mine = false
	if err := Save(ctx, db, p); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO practice_tasks VALUES ('a','{"practiceId":"a","sense":"other"}')`); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{"lang": "en", "kind": "collect", "at": 1, "wordId": "w", "practiceId": "older", "source": map[string]any{"usage": map[string]any{"sense": "rush"}}})
	if _, err := db.ExecContext(ctx, `INSERT INTO events(id,payload,received_at) VALUES ('collect',?,1)`, string(payload)); err != nil {
		t.Fatal(err)
	}
	check := func(want int) {
		t.Helper()
		h, err := HistoryForGeneration(ctx, db, "en", 10)
		if err != nil || len(h.Reviews) != 1 || len(h.Reviews[0].Unread) != want {
			t.Fatalf("review demand: %+v %v", h.Reviews, err)
		}
	}
	check(0)
	if _, err := db.ExecContext(ctx, `UPDATE practice_tasks SET payload='{"practiceId":"a","sense":"rush"}'`); err != nil {
		t.Fatal(err)
	}
	check(1)
	if _, err := db.ExecContext(ctx, `UPDATE practice_tasks SET payload='{"practiceId":"a"}'`); err != nil {
		t.Fatal(err)
	}
	check(0)
	if _, err := db.ExecContext(ctx, `DELETE FROM practice_tasks WHERE practice='a'`); err != nil {
		t.Fatal(err)
	}
	check(1)
}
