package delivery

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestChunkCollectionPreservesPublishedSelection(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	raw, err := os.ReadFile("../../../contracts/practice.json")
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
	checkStored := func(e wire.Event) {
		t.Helper()
		payload, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		if err := StoreEvent(ctx, db, e.ID, string(payload)); err != nil {
			t.Fatalf("%s: %v", e.ID, err)
		}
		if known, err := HasEvent(ctx, db, e.ID, string(payload)); err != nil || !known {
			t.Fatalf("%s not stored intact: %v", e.ID, err)
		}
	}
	for i, chunk := range p.Lines[0].Chunks {
		checkStored(wire.Event{ID: fmt.Sprint("lookup", i), Lang: "en", Kind: "lookup", At: 2, Day: "2026-05-28", PracticeID: p.ID,
			Source: &wire.Source{PracticeID: p.ID, Line: 0, Usage: chunk}})
	}
	collect := wire.Event{ID: "collect", Lang: "en", Kind: "collect", At: 2, Day: "2026-05-28", PracticeID: p.ID,
		Source: &wire.Source{PracticeID: p.ID, Line: 0, Usage: p.Lines[0].Chunks[0]}, WordID: "word",
		Memory: &wire.Memory{WordID: "word", Direction: "recognition", Algorithm: "FSRS-6", Parameters: "default-v1"}}
	checkStored(collect)
	for _, mutate := range []func(*wire.Usage){
		func(u *wire.Usage) { u.Meaning = "다른 뜻" },
		func(u *wire.Usage) { u.Lemma = "Can" },
		func(u *wire.Usage) { u.Sense = "chunk:en-train:0:3:16" },
	} {
		bad, source := collect, *collect.Source
		mutate(&source.Usage)
		bad.Source = &source
		if err := ValidateEvent(ctx, db, bad); !errors.Is(err, ErrInvalidEvent) {
			t.Fatalf("accepted forged chunk %+v: %v", source.Usage, err)
		}
	}
}

func TestSharedCardRetainsEachChunkOccurrence(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p := wire.Practice{ID: "wait", Lang: "en", Title: "잠시 기다리기", Category: "일상", Situation: "문을 닫으려는 동료를 부른다.", CreatedAt: 1,
		Lines: []wire.Line{
			{Mine: true, Text: "Hold on! Hold on!", Translation: "잠깐만! 잠깐만!", Uses: []wire.Usage{}, Chunks: []wire.Usage{
				{Start: 0, End: 7, Surface: "Hold on", Lemma: "Hold on", Meaning: "잠깐만", Sense: "chunk:wait:0:0:7"},
				{Start: 9, End: 16, Surface: "Hold on", Lemma: "Hold on", Meaning: "잠깐만", Sense: "chunk:wait:0:9:16"},
			}},
			{Text: "What happened?", Translation: "무슨 일이야?", Uses: []wire.Usage{
				{Start: 5, End: 13, Surface: "happened", Lemma: "happen", Meaning: "일어났다", Sense: "occur"},
			}},
		}}
	if err := publication.Save(ctx, db, p); err != nil {
		t.Fatal(err)
	}
	var events [2]string
	for i, u := range p.Lines[0].Chunks {
		e := wire.Event{
			ID: fmt.Sprint("collect", i), Kind: "collect", Lang: p.Lang, At: int64(2 + i), Day: "2026-05-28", PracticeID: p.ID,
			WordID: "shared", Memory: &wire.Memory{WordID: "shared", Direction: "recognition", Algorithm: "FSRS-6", Parameters: "default-v1"},
			Source: &wire.Source{PracticeID: p.ID, Line: 0, Usage: u},
		}
		raw, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		events[i] = string(raw)
		if i == 1 {
			e.Source.Usage.Sense = p.Lines[0].Chunks[0].Sense
			if err := ValidateEvent(ctx, db, e); !errors.Is(err, ErrInvalidEvent) {
				t.Fatalf("accepted another occurrence's position ID: %v", err)
			}
		}
	}
	// A new source can arrive before the first collection and be retried.
	for _, i := range []int{1, 0, 1} {
		if err := StoreEvent(ctx, db, fmt.Sprint("collect", i), events[i]); err != nil {
			t.Fatal(err)
		}
	}
	for i, payload := range events {
		if ok, err := HasEvent(ctx, db, fmt.Sprint("collect", i), payload); err != nil || !ok {
			t.Fatalf("missing occurrence %d: %v", i, err)
		}
	}
}
