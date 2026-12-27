package plan

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestPlanLessonsVariesExperiencesAfterConsumption(t *testing.T) {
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
	initial, err := Lessons(ctx, db, lex, "ja", 3)
	if err != nil || len(initial) != 3 {
		t.Fatalf("initial: %+v, %v", initial, err)
	}
	if initial[0].Category == initial[1].Category || initial[1].Category == initial[2].Category {
		t.Fatalf("repeated category in batch: %+v", initial)
	}
	raw, err := os.ReadFile("../../../../contracts/practice-ja.json")
	if err != nil {
		t.Fatal(err)
	}
	var p wire.Practice
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	p.Category = initial[0].Category
	if err := publication.Save(ctx, db, p); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO events(id,payload,received_at) VALUES('open',
        '{"id":"open","lang":"ja","kind":"open","practiceId":"ja-train","at":1780000000000,"progress":{"line":0}}',1)`)
	if err != nil {
		t.Fatal(err)
	}
	next, err := Lessons(ctx, db, lex, "ja", 1)
	if err != nil || len(next) != 1 || next[0].Category == initial[0].Category ||
		len(next[0].RecentSituations) == 0 || next[0].RecentSituations[0] != p.Situation {
		t.Fatalf("after consumption: %+v, %v", next, err)
	}
	if len(next[0].RecentOpenings) != 1 || next[0].RecentOpenings[0].Mine != p.Lines[0].Mine ||
		next[0].RecentOpenings[0].Text != p.Lines[0].Text {
		t.Fatalf("missing actual opening: %+v", next[0].RecentOpenings)
	}
	// Ratings do not change exposure planning.
	_, err = db.Exec(`INSERT INTO events(id,payload,received_at) VALUES('grade',
        '{"id":"grade","lang":"ja","kind":"grade","wordId":"hurry","at":1780000001000,"rating":1}',1)`)
	if err != nil {
		t.Fatal(err)
	}
	afterGrade, err := Lessons(ctx, db, lex, "ja", 1)
	if err != nil || afterGrade[0].Category != next[0].Category {
		t.Fatalf("grade changed plan: %+v, %v", afterGrade, err)
	}
	for _, n := range []int{0, 11} {
		if _, err := Lessons(ctx, db, lex, "ja", n); err == nil {
			t.Fatalf("accepted count %d", n)
		}
	}
}

func TestPlanScenesDeduplicates(t *testing.T) {
	got := planScenes([]string{"A scene", " a  scene ", "", "another", "third"}, 2)
	if len(got) != 2 || got[0] != "A scene" || got[1] != "another" {
		t.Fatal(got)
	}
}

func TestIndependentColdStartMenus(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "menu.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lex, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer lex.Close()
	seenTopics := map[string]bool{}
	seenFunctions := map[string]bool{}
	for _, lang := range []string{"en", "ja"} {
		first, err := Lessons(ctx, db, lex, lang, 3)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range first {
			if a.Interaction == "" || seenFunctions[a.Interaction] || seenTopics[a.Category] {
				t.Fatal(a)
			}
			seenFunctions[a.Interaction] = true
			seenTopics[a.Category] = true
		}
	}
}

func TestInteractionVariesAcrossRepeatedCatalogCycles(t *testing.T) {
	for _, lang := range []string{"en", "ja"} {
		for pos := 0; pos < 220; pos++ {
			if interaction(lang, pos) == interaction(lang, pos+1) || interaction(lang, pos) == interaction(lang, pos+len(lesson.Categories())) {
				t.Fatal(lang, pos)
			}
		}
	}
}
