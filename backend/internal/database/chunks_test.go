package database

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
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
