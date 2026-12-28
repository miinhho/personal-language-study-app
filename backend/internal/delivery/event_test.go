package delivery

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func publishedJapanesePractice(t *testing.T) *sql.DB {
	t.Helper()
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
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
	return db
}

func TestOmittedPlaybackLineValidatesOffsetAgainstFirstLine(t *testing.T) {
	ctx := t.Context()
	db := publishedJapanesePractice(t)
	const payload = `{"id":"pos","kind":"position","lang":"ja","at":1780000000000,
		"day":"2026-05-28","practiceId":"ja-train","progress":{"practiceId":"ja-train","offset":2}}`
	// Only the first line starts with 🚆, which occupies two UTF-16 units.
	split := strings.Replace(payload, `"offset":2`, `"offset":1`, 1)
	if err := StoreEvent(ctx, db, "pos", split); !errors.Is(err, ErrInvalidEvent) {
		t.Fatalf("accepted a position inside the first character: %v", err)
	}
	if err := StoreEvent(ctx, db, "pos", payload); err != nil {
		t.Fatal(err)
	}
	if known, err := HasEvent(ctx, db, "pos", payload); err != nil || !known {
		t.Fatalf("playback position not stored: %v", err)
	}
}

func TestStoreEventRequiresCoordinatesAndExactReplay(t *testing.T) {
	ctx := t.Context()
	db := publishedJapanesePractice(t)
	const payload = `{"id":"look","lang":"ja","kind":"lookup","at":1780000001000,"day":"2026-05-28",
		"practiceId":"ja-train","source":{"practiceId":"ja-train","line":0,
		"usage":{"start":0,"end":2,"surface":"🚆","lemma":"🚆","sense":"manual:ja-train:0:0:2","meaning":"시간에 맞출 수 있어?"}}}`
	for _, field := range []string{`"line":`, `"start":`} {
		for _, replacement := range []string{"", field + "null,"} {
			bad := strings.Replace(payload, field+"0,", replacement, 1)
			if err := StoreEvent(ctx, db, "look", bad); !errors.Is(err, ErrInvalidEvent) {
				t.Fatalf("accepted invalid %s: %v", field, err)
			}
		}
	}
	for range 2 {
		if err := StoreEvent(ctx, db, "look", payload); err != nil {
			t.Fatal(err)
		}
	}
	changed := strings.Replace(payload, "1780000001000", "1780000001001", 1)
	if err := StoreEvent(ctx, db, "look", changed); !errors.Is(err, ErrInvalidEvent) {
		t.Fatalf("conflicting replay: %v", err)
	}
	if known, err := HasEvent(ctx, db, "look", payload); err != nil || !known {
		t.Fatalf("original event lost: %v", err)
	}
}

func TestEventAgainstPersistedPractice(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "study.sqlite")
	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	var p wire.Practice
	var e wire.Event
	for name, dest := range map[string]any{"practice-ja": &p, "collect-ja": &e} {
		b, err := os.ReadFile("../../../contracts/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, dest); err != nil {
			t.Fatal(err)
		}
	}
	if err := publication.Save(ctx, db, p); err != nil {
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
	check := func(valid bool) {
		t.Helper()
		err := ValidateEvent(ctx, db, e)
		if valid && err != nil || !valid && !errors.Is(err, ErrInvalidEvent) {
			t.Fatalf("expected valid=%v, got %v", valid, err)
		}
	}
	check(true)
	e.Source.Usage.Sense = "ja:another"
	check(false)
	e.Source.Usage = wire.Usage{Start: 0, End: 2, Surface: "🚆", Lemma: "🚆", Sense: "manual:ja-train:0:0:2", Meaning: p.Lines[0].Translation}
	e.Source.Line = 0
	check(true)
	e.Source.Usage.Surface, e.Source.Usage.Lemma = "🚄", "🚄"
	check(false)

	e.Kind, e.Source, e.WordID, e.Memory = "position", nil, "", nil
	e.Progress = &wire.Progress{PracticeID: p.ID, Offset: 1}
	check(false) // between the two UTF-16 units of 🚆
	e.Progress.Offset = 2
	check(true)
	e.Progress.Offset = 100
	check(false)
	e.Progress.Offset = 0
	e.Lang = "en"
	check(false)
	e.Lang, e.Progress.Line = p.Lang, len(p.Lines)
	check(false)
}
