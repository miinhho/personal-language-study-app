package main

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/generator"
)

func TestMaintenanceBalancesCategoriesAfterLearnerInterest(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO situations VALUES(1,'업무','보고서 확인');
		INSERT INTO practices VALUES('old','en','보고서',1,1,'old');
		INSERT INTO events VALUES('open','{"kind":"open","lang":"en","practiceId":"old","at":1,"progress":{"line":0}}',1);`); err != nil {
		t.Fatal(err)
	}
	var categories []string
	a := &serverAdapter{lang: "en"}
	source := maintenanceSource(ctx, db, "en", 40, func(ctx context.Context, prompt string) (string, error) {
		if strings.HasPrefix(prompt, "Produce one") {
			_, raw, _ := strings.Cut(prompt, "Production data: ")
			var data struct {
				Assignment struct {
					Category string `json:"category"`
				} `json:"assignment"`
			}
			if err := json.NewDecoder(strings.NewReader(raw)).Decode(&data); err != nil {
				return "", err
			}
			categories = append(categories, data.Assignment.Category)
		}
		return a.generate(ctx, prompt)
	})
	if err := maintenancePass(ctx, db, soakLexicon(t), "en", 3, 0, 3, source); err != nil {
		t.Fatal(err)
	}
	if len(categories) != 3 || categories[0] != "업무" || categories[0] == categories[1] || categories[1] == categories[2] || categories[0] == categories[2] {
		t.Fatalf("expected interest first and balanced stock, got %v", categories)
	}
}

func TestMaintenanceSkipsDictionaryAboveLowWatermark(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, `INSERT INTO situations VALUES(1,'일상','상황');
		INSERT INTO practices VALUES('p','ja','제목',1,1,'fingerprint');`); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "missing.sqlite")
	generate := func(context.Context, string) (string, error) {
		t.Fatal("unexpected adapter call")
		return "", nil
	}
	if err := maintenancePass(ctx, db, missing, "ja", 3, 0, 1, generator.StockSource{Request: generate}); err != nil {
		t.Fatalf("stock above low watermark should skip dictionary: %v", err)
	}
	if err := maintenancePass(ctx, db, missing, "ja", 3, 1, 1, generator.StockSource{Request: generate}); err == nil {
		t.Fatal("expected missing dictionary error at low watermark")
	}
	if err := database.SetMaintenanceActive(ctx, db, "ja", false); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO pending_reviews(lang,payload) VALUES('ja','{}')`); err != nil {
		t.Fatal(err)
	}
	if err := maintenancePass(ctx, db, missing, "ja", 3, 0, 1, generator.StockSource{Request: generate}); err != nil {
		t.Fatalf("inactive pending work should wait for the low watermark: %v", err)
	}
	if err := maintenancePass(ctx, db, missing, "ja", 1, 0, 1, generator.StockSource{Request: generate}); err != nil {
		t.Fatalf("target already reached: %v", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := maintainStock(canceled, db, missing, "ja", 3, 0, 1, 40, generate); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled worker: %v", err)
	}
}

func TestMaintenanceDoesNotRefillForGradesAboveLowWatermark(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO situations VALUES(1,'교통','역에서'),(2,'일상','집에서');
        INSERT INTO practices VALUES('old','en','기차',1,1,'old'),('stock','en','집',2,2,'stock');
        INSERT INTO utterances VALUES('old',0,1,'train','기차','');
        INSERT INTO usages VALUES('old',0,0,5,'train','train','en:train','기차');
        INSERT INTO events VALUES
          ('open','{"kind":"open","lang":"en","practiceId":"old","at":1,"progress":{"line":0}}',1),
          ('collect','{"kind":"collect","lang":"en","practiceId":"old","wordId":"w","at":2,"source":{"usage":{"sense":"en:train","lemma":"train"}}}',2),
          ('grade','{"kind":"grade","lang":"en","wordId":"w","at":3,"rating":1,"memory":{"due":1}}',3);`); err != nil {
		t.Fatal(err)
	}
	calls := 0
	source := generator.StockSource{Request: func(context.Context, string) (string, error) {
		calls++
		return "", errors.New("unexpected generation")
	}}
	// Neither a difficult grade nor a pending job starts a new refill.
	if _, err := db.Exec(`INSERT INTO pending_reviews(lang,payload) VALUES('en','{}')`); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "missing.sqlite")
	if err := maintenancePass(ctx, db, missing, "en", 3, 0, 1, source); err != nil || calls != 0 {
		t.Fatalf("above low watermark: calls=%d err=%v", calls, err)
	}
	if active, err := database.MaintenanceActive(ctx, db, "en"); err != nil || active {
		t.Fatalf("unexpected active refill: %t %v", active, err)
	}
}

func TestMaintenanceContinuesPartialRefillAfterRestart(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "study.sqlite")
	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "offline.sqlite")
	if err := maintenancePass(ctx, db, missing, "en", 3, 0, 1, generator.StockSource{}); err == nil {
		t.Fatal("expected offline dictionary failure")
	}
	// Simulate one successful publication before a later call failed.
	if _, err := db.ExecContext(ctx, `INSERT INTO situations VALUES(1,'일상','상황');
		INSERT INTO practices VALUES('p','en','제목',1,1,'fingerprint');`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := maintenancePass(ctx, db, missing, "en", 3, 0, 1, generator.StockSource{}); err == nil {
		t.Fatal("partial refill must resume above the low watermark")
	}
	if active, err := database.MaintenanceActive(ctx, db, "en"); err != nil || !active {
		t.Fatalf("lost refill intent: %t %v", active, err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO practices VALUES('q','en','제목',1,2,'f2'),('r','en','제목',1,3,'f3')`); err != nil {
		t.Fatal(err)
	}
	if err := maintenancePass(ctx, db, missing, "en", 3, 0, 1, generator.StockSource{}); err != nil {
		t.Fatal(err)
	}
	if active, err := database.MaintenanceActive(ctx, db, "en"); err != nil || active {
		t.Fatalf("completed refill still active: %t %v", active, err)
	}
}

func TestCallBudgetPersistsAcrossWorkers(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "study.sqlite")
	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	calls := 0
	budget := &callBudget{db: db, lang: "en", limit: 5}
	bounded := budget.wrap(func(context.Context, string) (string, error) {
		calls++
		return "", errors.New("adapter failed")
	})
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := bounded(canceled, ""); !errors.Is(err, context.Canceled) || calls != 0 {
		t.Fatalf("canceled call: calls=%d err=%v", calls, err)
	}
	for range 2 {
		_, _ = bounded(t.Context(), "")
	}
	second, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	budget = &callBudget{db: second, lang: "en", limit: 5}
	bounded = budget.wrap(func(context.Context, string) (string, error) {
		calls++
		return "", nil
	})
	for range 3 {
		if _, err := bounded(ctx, "review"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := bounded(ctx, ""); !errors.Is(err, errDailyCalls) || calls != 5 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
	if _, err := (&callBudget{db: second, lang: "ja", limit: 5}).wrap(func(context.Context, string) (string, error) { return "ok", nil })(ctx, ""); err != nil {
		t.Fatalf("other language budget: %v", err)
	}
}

func TestMaintenanceOptions(t *testing.T) {
	for _, args := range [][]string{
		{"-maintain", "10"},
		{"-maintain", "5", "-low", "5", "--", "adapter"},
		{"-maintain", "10", "-daily-calls", "0", "--", "adapter"},
		{"-maintain", "10", "-target", "10", "--", "adapter"},
		{"-check", "-low", "0"},
	} {
		if err := run(t.Context(), args); err == nil {
			t.Fatalf("accepted invalid options %v", args)
		}
	}
}
