package main

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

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

func TestCallBudgetCountsEveryInvocationAndResetsAtUTCDate(t *testing.T) {
	budget := &callBudget{limit: 2}
	day := time.Date(2026, 12, 26, 23, 59, 0, 0, time.UTC)
	for range 2 {
		if err := budget.take(day); err != nil {
			t.Fatal(err)
		}
	}
	if err := budget.take(day); !errors.Is(err, errDailyCalls) {
		t.Fatalf("expected limit: %v", err)
	}
	if err := budget.take(day.Add(-24 * time.Hour)); !errors.Is(err, errDailyCalls) {
		t.Fatalf("clock rollback reset the limit: %v", err)
	}
	if err := budget.take(day.Add(time.Minute)); err != nil || budget.used != 1 {
		t.Fatalf("new UTC day: used=%d err=%v", budget.used, err)
	}
	calls := 0
	bounded := (&callBudget{limit: 2}).wrap(func(context.Context, string) (string, error) {
		calls++
		return "", errors.New("adapter failed")
	})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := bounded(ctx, ""); !errors.Is(err, context.Canceled) || calls != 0 {
		t.Fatalf("canceled call: calls=%d err=%v", calls, err)
	}
	for range 2 {
		_, _ = bounded(t.Context(), "")
	}
	if _, err := bounded(t.Context(), ""); !errors.Is(err, errDailyCalls) || calls != 2 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
	budget = &callBudget{limit: 4}
	bounded = budget.wrap(func(context.Context, string) (string, error) {
		calls++
		return "", nil
	})
	if err := budget.beforeGroup(4); err != nil {
		t.Fatal(err)
	}
	if _, err := bounded(t.Context(), "draft"); err != nil {
		t.Fatal(err)
	}
	if err := budget.beforeGroup(4); !errors.Is(err, errDailyCalls) {
		t.Fatalf("started a candidate without four calls remaining: %v", err)
	}
	if err := budget.beforeGroup(3); err != nil {
		t.Fatalf("could not resume with three calls remaining: %v", err)
	}
	if _, err := bounded(t.Context(), "editorial review"); err != nil {
		t.Fatal(err)
	}
	if _, err := bounded(t.Context(), "lexical review"); err != nil || budget.used != 3 {
		t.Fatalf("could not finish reviews: used=%d err=%v", budget.used, err)
	}
	if _, err := bounded(t.Context(), "release judge"); err != nil || budget.used != 4 {
		t.Fatalf("could not finish release: used=%d err=%v", budget.used, err)
	}
}

func TestMaintenanceOptions(t *testing.T) {
	for _, args := range [][]string{
		{"-maintain", "10"},
		{"-maintain", "5", "-low", "5", "--", "adapter"},
		{"-maintain", "10", "-daily-calls", "1", "--", "adapter"},
		{"-maintain", "10", "-daily-calls", "2", "--", "adapter"},
		{"-maintain", "10", "-daily-calls", "3", "--", "adapter"},
		{"-maintain", "10", "-target", "10", "--", "adapter"},
		{"-check", "-low", "0"},
	} {
		if err := run(t.Context(), args); err == nil {
			t.Fatalf("accepted invalid options %v", args)
		}
	}
}
