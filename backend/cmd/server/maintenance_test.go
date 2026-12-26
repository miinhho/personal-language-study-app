package main

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/generator"
)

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
	if err := maintenancePass(ctx, db, missing, "ja", 3, 0, 1, generator.StockSource{Request: generate}); err == nil {
		t.Fatal("pending review should resume above the low watermark")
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

func TestMaintenancePrioritizesDueOnlyWhenSpaceIsAvailable(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lexPath := filepath.Join(t.TempDir(), "lex.sqlite")
	lex, err := sql.Open("sqlite3", lexPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lex.Exec(`CREATE TABLE senses(id,lang,lemma,gloss,reading);
        INSERT INTO senses VALUES('rail','en','train','railway cars','');`); err != nil {
		t.Fatal(err)
	}
	if err := lex.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO situations VALUES(1,'교통','역에서'),(2,'일상','집에서');
        INSERT INTO practices VALUES('old','en','기차',1,1,'old'),('stock','en','집',2,2,'stock');
        INSERT INTO utterances VALUES('old',0,1,'train','기차','');
        INSERT INTO usages VALUES('old',0,0,5,'train','train','rail','기차');
        INSERT INTO events VALUES
          ('open','{"kind":"open","lang":"en","practiceId":"old","at":1,"progress":{"line":0}}',1),
          ('collect','{"kind":"collect","lang":"en","practiceId":"old","wordId":"w","at":2,"source":{"usage":{"sense":"rail","lemma":"train"}}}',2);`); err != nil {
		t.Fatal(err)
	}
	stop := errors.New("stop at planning")
	calls := 0
	source := generator.StockSource{Planned: true, Request: func(context.Context, string) (string, error) {
		calls++
		return "", stop
	}}
	// An ungraded collection does not spend calls above the low watermark.
	if err := maintenancePass(ctx, db, lexPath, "en", 3, 0, 1, source); err != nil || calls != 0 {
		t.Fatalf("ungraded: calls=%d err=%v", calls, err)
	}
	if _, err := db.Exec(`INSERT INTO events VALUES
        ('grade','{"kind":"grade","lang":"en","wordId":"w","at":3,"rating":1,"memory":{"due":9999999999999}}',3)`); err != nil {
		t.Fatal(err)
	}
	if err := maintenancePass(ctx, db, lexPath, "en", 1, 0, 1, source); err != nil || calls != 0 {
		t.Fatalf("full stock: calls=%d err=%v", calls, err)
	}
	if err := maintenancePass(ctx, db, lexPath, "en", 3, 0, 1, source); !errors.Is(err, stop) || calls != 1 {
		t.Fatalf("priority: calls=%d err=%v", calls, err)
	}
	if active, err := database.MaintenanceActive(ctx, db, "en"); err != nil || active {
		t.Fatalf("priority activated ordinary refill: %t %v", active, err)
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
	if err := budget.beforeGroup(ctx, 5); err != nil {
		t.Fatal(err)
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
	if err := budget.beforeGroup(ctx, 5); !errors.Is(err, errDailyCalls) {
		t.Fatalf("started a candidate without five calls remaining: %v", err)
	}
	if err := budget.beforeGroup(ctx, 3); err != nil {
		t.Fatalf("could not resume with three calls remaining: %v", err)
	}
	for range 3 {
		if _, err := bounded(ctx, "review"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := bounded(ctx, ""); !errors.Is(err, errDailyCalls) || calls != 5 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
	if err := (&callBudget{db: second, lang: "ja", limit: 5}).beforeGroup(ctx, 5); err != nil {
		t.Fatalf("other language budget: %v", err)
	}
}

func TestMaintenanceOptions(t *testing.T) {
	for _, args := range [][]string{
		{"-maintain", "10"},
		{"-maintain", "5", "-low", "5", "--", "adapter"},
		{"-maintain", "10", "-daily-calls", "1", "--", "adapter"},
		{"-maintain", "10", "-daily-calls", "2", "--", "adapter"},
		{"-maintain", "10", "-daily-calls", "3", "--", "adapter"},
		{"-maintain", "10", "-daily-calls", "4", "--", "adapter"},
		{"-maintain", "10", "-target", "10", "--", "adapter"},
		{"-check", "-low", "0"},
	} {
		if err := run(t.Context(), args); err == nil {
			t.Fatalf("accepted invalid options %v", args)
		}
	}
}
