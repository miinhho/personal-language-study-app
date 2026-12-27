package plan_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
	"github.com/miinhho/personal-language-study-app/backend/internal/generator"
	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// A lookup result is not enough: the suggestions must reach the writer
// while excluding known, reserved and contradictory meanings.
func TestRelatedSensesReachWriter(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lex := lessontest.Lexicon(t)
	_, err = lex.Exec(`INSERT INTO senses VALUES
        ('trust','en','trust','rely on',''),('doubt','en','doubt','be unsure',''),
        ('depend','en','depend','rely on someone','');
        INSERT INTO relations VALUES ('bank','train','embedding',1),
          ('bank','trust','synonym',1),('bank','doubt','embedding',1),
          ('trust','doubt','antonym',1), ('bank','depend','embedding',0.9);`)
	if err != nil {
		t.Fatal(err)
	}
	for i, w := range []struct{ id, text string }{{"bank", "bank on"}, {"trust", "trust"}, {"train", "train"}} {
		at := int64(i + 1)
		use := wire.Usage{End: len(w.text), Surface: w.text, Lemma: w.text, Sense: w.id, Meaning: "뜻"}
		p := wire.Practice{ID: w.id, Lang: "en", Category: "일상", Title: "제목", Situation: "대화", CreatedAt: at,
			Lines: []wire.Line{{Mine: true, Text: w.text, Translation: "첫 발화", Uses: []wire.Usage{use}}, {Text: "OK.", Translation: "그래.", Uses: []wire.Usage{}}}}
		if err := publication.Save(ctx, db, p); err != nil {
			t.Fatal(err)
		}
		if w.id == "train" {
			continue
		}
		e := wire.Event{ID: "open_" + p.ID, Lang: "en", Kind: "open", Day: "2027-01-01", At: at, PracticeID: p.ID, Progress: &wire.Progress{PracticeID: p.ID, FirstAt: &at, LastAt: &at}}
		data, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		if err := delivery.StoreEvent(ctx, db, e.ID, string(data)); err != nil {
			t.Fatal(err)
		}
	}
	stop := errors.New("writer request captured")
	publisher := generator.Publisher{Request: func(_ context.Context, prompt string) (string, error) {
		_, raw, ok := strings.Cut(prompt, "Production data: ")
		var request struct {
			Assignment struct {
				Related []struct {
					Sense string `json:"sense"`
				} `json:"relatedSenses"`
				Stock []string `json:"stockLemmas"`
			} `json:"assignment"`
		}
		if !ok || json.Unmarshal([]byte(raw), &request) != nil {
			t.Fatal(prompt)
		}
		a := request.Assignment
		if len(a.Related) != 1 || a.Related[0].Sense != "depend" || !slices.Equal(a.Stock, []string{"train"}) {
			t.Fatalf("unexpected writer context %+v", a)
		}
		return "", stop
	}}
	if err := publisher.Daily(ctx, db, lex, "en"); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	var frozen string
	if err := db.QueryRow("SELECT assignments FROM daily_plans WHERE lang='en'").Scan(&frozen); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"recentOpenings", "recentSituations", "stockLemmas"} {
		if strings.Contains(frozen, field) {
			t.Fatalf("daily plan captured transient writer field %q", field)
		}
	}
}
