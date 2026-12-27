package publication

import (
	"path/filepath"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
)

func TestFocusSensesIgnoreIncidentalAnnotations(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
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
		h, err := learner.ExposureHistory(ctx, db, "en")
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
	h, err := learner.ExposureHistory(ctx, db, "en")
	if err != nil || !h.StockSenses["incidental"] {
		t.Fatal(h.StockSenses, err)
	}
}
