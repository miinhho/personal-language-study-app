package generator

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"encoding/json"
	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestPlanLessonsUsesRealHistoryAndDictionary(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lex, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer lex.Close()
	lex.SetMaxOpenConns(1)
	if _, err := lex.Exec(`CREATE TABLE senses(id TEXT,lang TEXT,lemma TEXT,gloss TEXT,reading TEXT);
        INSERT INTO senses VALUES('ja:hurry','ja','急ぐ','hurry','いそぐ')`); err != nil {
		t.Fatal(err)
	}
	fresh, err := planLessons(ctx, db, lex, "ja", 2, false)
	if err != nil || len(fresh) != 2 || fresh[0].Sense != "" || fresh[0].Category == fresh[1].Category {
		t.Fatalf("fresh assignments: %+v, %v", fresh, err)
	}
	priority, err := planLessons(ctx, db, lex, "ja", 1, true)
	if err != nil || len(priority) != 0 {
		t.Fatalf("cold priority: %+v, %v", priority, err)
	}
	raw, err := os.ReadFile("../../../contracts/practice-ja.json")
	if err != nil {
		t.Fatal(err)
	}
	var p wire.Practice
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	if err := database.Save(ctx, db, p); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile("../../../contracts/collect-ja.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := database.StoreEvent(ctx, db, "collect-hurry", string(raw)); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO events(id,payload,received_at) VALUES('grade',
        '{"id":"grade","lang":"ja","kind":"grade","wordId":"hurry","at":1780000002000,"rating":2,"direction":"recognition","memory":{"due":1780000602000}}',1)`)
	if err != nil {
		t.Fatal(err)
	}
	priority, err = planLessons(ctx, db, lex, "ja", 1, true)
	if err != nil || len(priority) != 1 || priority[0].Sense != "ja:hurry" || !priority[0].Priority || len(priority[0].PreviousSituations) != 1 {
		t.Fatalf("priority: %+v, %v", priority, err)
	}
	general, err := generalLesson(ctx, db, lex, "ja")
	if err != nil || general.Sense != "" || len(general.RecentSituations) == 0 {
		t.Fatalf("general fallback: %+v, %v", general, err)
	}
}

func TestPlanReviewCoverage(t *testing.T) {
	r := database.ReviewHistory{Seen: []string{"A scene"}, Unread: []string{"a  scene"}, Offered: []string{"new scene"}}
	if planReviewUncovered(r) {
		t.Fatal("offered scene should cover the review")
	}
	r.Offered = nil
	if !planReviewUncovered(r) {
		t.Fatal("only previously seen scenes should not cover the review")
	}
}
