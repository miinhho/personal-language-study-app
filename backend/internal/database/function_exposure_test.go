package database

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
)

func TestFunctionExposureCountsDistinctPracticesWithActivity(t *testing.T) {
	ctx := t.Context()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	addPractice := func(id, function, grammar string) {
		t.Helper()
		if err := Save(ctx, db, reviewPractice(id, "Reply "+id)); err != nil {
			t.Fatal(err)
		}
		payload, err := json.Marshal(map[string]string{"practiceId": id, "function": function, "grammarFocus": grammar})
		if err != nil {
			t.Fatal(err)
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if err := recordStage(ctx, tx, "en", "run", "published_scene", string(payload)); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	addEvent := func(id, practice, lang, kind string, at int) {
		t.Helper()
		payload, err := json.Marshal(map[string]any{"kind": kind, "lang": lang, "practiceId": practice, "at": at})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, "INSERT INTO events(id,payload,received_at) VALUES(?,?,0)", id, string(payload)); err != nil {
			t.Fatal(err)
		}
	}
	addPractice("a", "request", "can")
	addPractice("b", "request", "can")
	addPractice("c", "request", "could")
	addPractice("d", "unseen", "other")
	addEvent("1", "a", "en", "open", 1)
	addEvent("2", "a", "en", "repeat", 2)
	addEvent("3", "a", "en", "lookup", 3)
	addEvent("4", "b", "en", "lookup", 4)
	addEvent("5", "c", "en", "repeat", 5)
	addEvent("6", "d", "en", "play", 6)
	addEvent("7", "d", "en", "bookmark", 7)
	addEvent("8", "d", "ja", "open", 8)
	got, err := FunctionExposure(ctx, db, "en")
	want := []FunctionPractice{{Function: "request", GrammarFocus: "could", Practices: 1, LastExposure: 5}, {Function: "request", GrammarFocus: "can", Practices: 2, LastExposure: 4}}
	if err != nil || len(got) != len(want) {
		t.Fatalf("exposure: %+v %v", got, err)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("exposure: %+v, want %+v", got, want)
		}
	}
	for i := range 18 {
		id := fmt.Sprintf("extra%02d", i)
		addPractice(id, id, "grammar")
		addEvent(id, id, "en", "open", 100+i)
	}
	got, err = FunctionExposure(ctx, db, "en")
	if err != nil || len(got) != 16 || got[0].Function != "extra17" || got[15].Function != "extra02" {
		t.Fatalf("bounded exposure: %+v %v", got, err)
	}
	if _, err := FunctionExposure(ctx, db, "other"); err == nil {
		t.Fatal("invalid language accepted")
	}
}
