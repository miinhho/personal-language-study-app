package learner_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func trainDialogue(t *testing.T) wire.Practice {
	t.Helper()
	raw, err := os.ReadFile("../../../contracts/practice-ja.json")
	if err != nil {
		t.Fatal(err)
	}
	var p wire.Practice
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestExposureHistoryIncludesUnopenedSameDayOpening(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p := trainDialogue(t)
	p.Lines = append(p.Lines,
		wire.Line{Text: "どっち？", Translation: "어느 쪽?", Uses: []wire.Usage{}},
		wire.Line{Mine: true, Text: "こっちだよ。", Translation: "이쪽이야.", Uses: []wire.Usage{}},
	)
	if err := publication.Save(ctx, db, p); err != nil {
		t.Fatal(err)
	}
	h, err := learner.ExposureHistory(ctx, db, "ja")
	if err != nil || len(h.RecentOpenings) != 1 {
		t.Fatalf("history: %+v, %v", h, err)
	}
	opening := h.RecentOpenings[0]
	if opening.Mine != p.Lines[0].Mine || opening.Text != p.Lines[0].Text || opening.Category != p.Category || opening.LearnerReply != p.Lines[1].Text {
		t.Fatalf("opening: %+v", opening)
	}
	if !slices.Equal(opening.LearnerTurns, []string{p.Lines[1].Text, p.Lines[3].Text}) {
		t.Fatalf("learner turns: %v", opening.LearnerTurns)
	}
	other, err := learner.ExposureHistory(ctx, db, "en")
	if err != nil || other.Published != 0 || len(other.RecentOpenings) != 0 {
		t.Fatalf("other language: %+v, %v", other, err)
	}
}

func TestHistoryCountsAllPublicationsButBoundsPrompt(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p := trainDialogue(t)
	p.Lines[0].Mine, p.Lines[1].Mine = true, false
	// A single unread practice must survive even when many custom
	// categories have more publications and it leaves the scene window.
	original := p.Category
	for i := 0; i < 101; i++ {
		if i > 0 {
			p.Category = fmt.Sprintf("수입 분류 %d", i%25)
		}
		p.ID = fmt.Sprintf("ja-%d", i)
		p.CreatedAt++
		p.Lines[1].Text = fmt.Sprintf("急いで行こう。%d", i)
		if i == 100 {
			for _, text := range []string{"ありがとう。", "何番線？", strings.Repeat("駅", 251), "またね。"} {
				p.Lines = append(p.Lines, wire.Line{Mine: true, Text: text, Translation: "번역", Uses: []wire.Usage{}}, p.Lines[1])
			}
		}
		if err := publication.Save(ctx, db, p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO events(id,payload,received_at)
		VALUES('opened','{"kind":"open","lang":"ja","practiceId":"ja-1","at":1}',1)`); err != nil {
		t.Fatal(err)
	}
	h, err := learner.ExposureHistory(ctx, db, "ja")
	if err != nil {
		t.Fatal(err)
	}
	if h.Published != 101 || h.UnreadByCategory[original] != 1 || h.UnreadByCategory["수입 분류 1"] != 3 || len(h.RecentSituations) != 100 || len(h.RecentOpenings) != 12 {
		t.Fatalf("published %d, unread %v, scenes %d, openings %d", h.Published, h.UnreadByCategory, len(h.RecentSituations), len(h.RecentOpenings))
	}
	scenes, err := learner.RecentSituations(ctx, db, "ja")
	if err != nil || !slices.Equal(scenes, h.RecentSituations) {
		t.Fatal("reviewer received a different history", err)
	}
	opening := h.RecentOpenings[0]
	want := []string{p.Lines[0].Text, "ありがとう。", "何番線？", strings.Repeat("駅", 250)}
	if !opening.Mine || opening.LearnerReply != "" || !slices.Equal(opening.LearnerTurns, want) {
		t.Fatalf("learner opening: %+v", opening)
	}
}
