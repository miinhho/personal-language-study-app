package learner_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestExposureHistoryIncludesUnopenedSameDayOpening(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	raw, err := os.ReadFile("../../../contracts/practice-ja.json")
	if err != nil {
		t.Fatal(err)
	}
	var p wire.Practice
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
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
	other, err := learner.ExposureHistory(ctx, db, "en")
	if err != nil || len(other.RecentOpenings) != 0 {
		t.Fatalf("other language: %+v, %v", other, err)
	}
}
