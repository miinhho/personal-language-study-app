package main

import (
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestBackfillPreservesOriginalAndLearningHistory(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	fixture := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile("../../../contracts/" + name + ".json")
		check(err)
		return data
	}
	ctx := t.Context()
	dir := t.TempDir()
	path := filepath.Join(dir, "study.db")
	db, err := database.Open(ctx, path)
	check(err)
	defer db.Close()
	exec := func(query string) {
		t.Helper()
		_, err := db.Exec(query)
		check(err)
	}
	var en, ja wire.Practice
	check(json.Unmarshal(fixture("practice"), &en))
	check(json.Unmarshal(fixture("practice-ja"), &ja))
	en.Lines[0].Uses[0].BaseMeaning = "시간에 맞추다"
	check(publication.Save(ctx, db, en))
	check(publication.Save(ctx, db, ja))
	var history []wire.Event
	for _, name := range []string{"collect-ja", "grade-ja"} {
		raw := fixture(name)
		e, err := wire.DecodeEvent(raw)
		check(err)
		check(delivery.StoreEvent(ctx, db, e.ID, string(raw)))
		history = append(history, e)
	}
	exec(`UPDATE outbox SET acked_at=1,attempts=5;
 INSERT INTO downlink_v2(practice,delivery_id,digest) VALUES('ja-train','old','old')`)
	const input = `[{"id":"ja-train","line":0,"start":3,"sense":"ja:arrive","baseMeaning":"때를 맞추다"},
 {"id":"ja-train","line":1,"start":0,"sense":"ja:hurry","baseMeaning":"서두르다"}]`
	glosses, err := parse([]byte(input))
	check(err)
	delete(glosses, occurrence{"ja-train", 1, 0, "ja:hurry"})
	if _, err := backfill(ctx, db, nil, glosses); err == nil {
		t.Fatal("accepted missing gloss")
	}
	if p, err := delivery.NextPendingPractice(ctx, db, ""); err != nil || p != nil {
		t.Fatal("partial delivery", err, p)
	}
	for _, want := range []int{2, 0} {
		glosses, err := parse([]byte(input))
		check(err)
		n, err := backfill(ctx, db, nil, glosses)
		check(err)
		if n != want {
			t.Fatalf("updated %d, want %d", n, want)
		}
	}
	var queued int
	check(db.QueryRow(`SELECT count(*) FROM outbox o JOIN downlink_v2 d ON d.practice=o.id
 JOIN practice_documents p ON p.id=o.id WHERE p.payload=o.payload AND o.acked_at IS NULL
 AND o.attempts=0 AND d.delivery_id<>'old'`).Scan(&queued))
	if queued != 2 {
		t.Fatalf("new deliveries = %d", queued)
	}
	// A V1 receipt can outlive the backfill. It cannot confirm the V2
	// delivery, and must remain until the new payload is acknowledged.
	legacy, err := json.Marshal(ja)
	check(err)
	if ok, err := delivery.CanPrunePractice(ctx, db, ja.ID, string(legacy)); err != nil || ok {
		t.Fatal("premature cleanup", err)
	}
	exec("UPDATE outbox SET acked_at=2")
	if ok, err := delivery.HasAcknowledgedPractice(ctx, db, ja.ID, string(legacy)); err != nil || ok {
		t.Fatal("accepted stale ACK", err)
	}
	if ok, err := delivery.CanPrunePractice(ctx, db, ja.ID, string(legacy)); err != nil || !ok {
		t.Fatal("retained matching legacy receipt", err)
	}
	changed := ja
	changed.Title += "!"
	different, err := json.Marshal(changed)
	check(err)
	if ok, err := delivery.CanPrunePractice(ctx, db, ja.ID, string(different)); err != nil || ok {
		t.Fatal("pruned unrelated receipt", err)
	}

	exec("DELETE FROM downlink_v2; DELETE FROM outbox")
	backup, restored := filepath.Join(dir, "backup.db"), filepath.Join(dir, "restored.db")
	check(database.Backup(ctx, path, backup))
	check(database.Restore(ctx, backup, restored))
	recovered, err := database.Open(ctx, restored)
	check(err)
	defer recovered.Close()
	check(delivery.ValidateEvent(ctx, recovered, history[0]))
	forged := history[0]
	source := *forged.Source
	source.Usage.BaseMeaning = "서두르다"
	forged.Source = &source
	if !errors.Is(delivery.ValidateEvent(ctx, recovered, forged), delivery.ErrInvalidEvent) {
		t.Fatal("supplement changed collection identity")
	}
	check(publication.CheckEnrichment(ctx, recovered, ja))
	var practices []wire.Practice
	var events []wire.Event
	check(delivery.Restore(ctx, recovered, func(line []byte) error {
		var row struct {
			Practice *wire.Practice `json:"practice"`
			Event    *wire.Event    `json:"event"`
		}
		if err := json.Unmarshal(line, &row); err != nil {
			return err
		}
		if row.Practice != nil {
			practices = append(practices, *row.Practice)
		} else {
			events = append(events, *row.Event)
		}
		return nil
	}))
	if !reflect.DeepEqual(history, events) {
		t.Fatal("changed collection or grade")
	}
	if len(practices) != 2 || practices[0].Study == nil || practices[1].Study == nil ||
		practices[0].Study.Lines[0].Uses[0].BaseMeaning != "시간에 맞추다" || practices[1].Study.Lines[0].Uses[0].BaseMeaning != "때를 맞추다" {
		t.Fatal("missing restored supplement")
	}
	practices[0].Study, practices[1].Study = nil, nil
	if !reflect.DeepEqual(practices, []wire.Practice{en, ja}) {
		t.Fatal("changed original")
	}
}
