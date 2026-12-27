package plan

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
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
	lex := lessontest.NewLexicon(t, ":memory:")
	initial, err := Lessons(ctx, db, lex, "ja", 3)
	if err != nil || len(initial) != 3 {
		t.Fatalf("initial: %+v, %v", initial, err)
	}
	if initial[0].Category == initial[1].Category || initial[1].Category == initial[2].Category {
		t.Fatalf("repeated category in batch: %+v", initial)
	}
	p := trainPractice(t)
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
	if err != nil || len(next) != 1 || next[0].Category == initial[0].Category {
		t.Fatalf("after consumption: %+v, %v", next, err)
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
	lex := lessontest.NewLexicon(t, ":memory:")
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

func trainPractice(t *testing.T) wire.Practice {
	t.Helper()
	raw, err := os.ReadFile("../../../../contracts/practice-ja.json")
	if err != nil {
		t.Fatal(err)
	}
	var p wire.Practice
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}

	return p
}

func TestCategoryRecencyUsesPublicationOrderWhenScenesRepeat(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p := trainPractice(t)
	publish := func(category, description string) {
		p.CreatedAt++
		p.ID = fmt.Sprintf("ja-%d", p.CreatedAt)
		p.Lines[1].Text = fmt.Sprintf("急いで行こう。%d", p.CreatedAt)
		p.Category, p.Situation = category, description
		if err := publication.Save(ctx, db, p); err != nil {
			t.Fatal(err)
		}
	}

	labels := lesson.Categories()
	a, b := labels[0], labels[1]
	for _, other := range labels[2:] {
		publish(other, other)
		publish(other, other)
	}
	// At equal stock, the latest three publications are A/x, B/y, A/x.
	// Old publications with the same description must not age the latest A.
	publish(a, "역으로 가는 길")
	if _, err := db.Exec(`INSERT INTO events(id,payload,received_at)
        VALUES('open', json_object('kind','open','lang','ja','practiceId',?,'at',?),1)`, p.ID, p.CreatedAt); err != nil {
		t.Fatal(err)
	}
	publish(b, "기차 탑승 전")
	publish(a, "역으로 가는 길")
	assignments, err := Lessons(ctx, db, lessontest.NewLexicon(t, ":memory:"), "ja", 1)
	if err != nil {
		t.Fatal(err)
	}
	if assignments[0].Category != b {
		t.Fatalf("want older category %q, got %q", b, assignments[0].Category)
	}
}
