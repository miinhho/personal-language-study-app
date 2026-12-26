package database

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
	"github.com/pressly/goose/v3"
)

func TestChunkCollectionUsesPublishedSelectionWithoutDictionaryPersonalization(t *testing.T) {
	ctx := t.Context()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	raw, err := os.ReadFile("../../../contracts/practice-chunks.json")
	if err != nil {
		t.Fatal(err)
	}
	var p wire.Practice
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	if err := Save(ctx, db, p); err != nil {
		t.Fatal(err)
	}
	// The relay validates the exact outbox payload with strict decoding.
	var outbox string
	if err := db.QueryRowContext(ctx, `SELECT payload FROM outbox WHERE id=?`, p.ID).Scan(&outbox); err != nil {
		t.Fatal(err)
	}
	var decoded wire.Practice
	if err := jsonv2.Unmarshal([]byte(outbox), &decoded, jsonv2.RejectUnknownMembers(true)); err != nil || decoded.Validate() != nil || !reflect.DeepEqual(decoded.Lines[0].Chunks, p.Lines[0].Chunks) {
		t.Fatalf("relay payload lost chunks: %+v %v", decoded, err)
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM chunks WHERE practice=? AND line=0`, p.ID).Scan(&count); err != nil || count != 3 {
		t.Fatalf("nested chunks were not preserved: %d %v", count, err)
	}
	for i, chunk := range p.Lines[0].Chunks {
		e := wire.Event{ID: fmt.Sprint("lookup", i), Lang: "en", Kind: "lookup", At: 2, Day: "2026-05-28", PracticeID: p.ID,
			Source: &wire.Source{PracticeID: p.ID, Line: 0, Usage: chunk}}
		if err := ValidateEvent(ctx, db, e); err != nil {
			t.Fatalf("nested chunk %d: %v", i, err)
		}
		payload, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		if err := StoreEvent(ctx, db, e.ID, string(payload)); err != nil {
			t.Fatal(err)
		}
	}
	chunk := p.Lines[0].Chunks[0]
	e := wire.Event{ID: "lookup", Lang: "en", Kind: "lookup", At: 2, Day: "2026-05-28", PracticeID: p.ID,
		Source: &wire.Source{PracticeID: p.ID, Line: 0, Usage: chunk}}
	if err := ValidateEvent(ctx, db, e); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*wire.Usage){
		func(u *wire.Usage) { u.Meaning = "다른 뜻" },
		func(u *wire.Usage) { u.Lemma = "Can" },
		func(u *wire.Usage) { u.Sense = "chunk:en-train:0:3:16" },
	} {
		bad, source := e, *e.Source
		mutate(&source.Usage)
		bad.Source = &source
		if err := ValidateEvent(ctx, db, bad); !errors.Is(err, ErrInvalidEvent) {
			t.Fatalf("accepted forged chunk %+v: %v", source.Usage, err)
		}
	}
	collect := e
	collect.ID, collect.Kind, collect.WordID = "collect", "collect", "word"
	collect.Memory = &wire.Memory{WordID: "word", Direction: "recognition", Algorithm: "FSRS-6", Parameters: "default-v1"}
	for _, event := range []wire.Event{e, collect} {
		payload, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		if err := StoreEvent(ctx, db, event.ID, string(payload)); err != nil {
			t.Fatal(err)
		}
	}
	profile, err := LearnerForGeneration(ctx, db, "en")
	if err != nil || profile.ExposedSenses != 0 || len(profile.Anchors) != 0 {
		t.Fatalf("chunk treated as vocabulary: %+v %v", profile, err)
	}
	history, err := HistoryForGeneration(ctx, db, "en", 10)
	if err != nil || len(history.Reviews) != 0 {
		t.Fatalf("chunk review target: %+v %v", history.Reviews, err)
	}
}

func TestNestedChunksMigrationPreservesExistingSelections(t *testing.T) {
	ctx := t.Context()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, migrations)
	if err != nil {
		t.Fatal(err)
	}
	for range 4 {
		if _, err := provider.Down(ctx); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile("../../../contracts/practice-chunks.json")
	if err != nil {
		t.Fatal(err)
	}
	var p wire.Practice
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	p.Lines[0].Chunks = p.Lines[0].Chunks[:1]
	if err := Save(ctx, db, p); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	var sense string
	if err := db.QueryRowContext(ctx, `SELECT sense FROM chunks WHERE practice=?`, p.ID).Scan(&sense); err != nil || sense != p.Lines[0].Chunks[0].Sense {
		t.Fatalf("migrated chunk: %q %v", sense, err)
	}
}
