package delivery

import (
	"database/sql"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func storeSetting(t *testing.T, db *sql.DB, id, stream string, sequence, at int64) {
	t.Helper()
	var e wire.Event
	readContract(t, "generation", &e)
	e.ID, e.At = id, at
	if stream != "" {
		e.Stream, e.Sequence = &stream, &sequence
	}
	payload, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	if err = StoreEvent(t.Context(), db, id, string(payload)); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreReviewAfterLegacyCollection(t *testing.T) {
	ctx := t.Context()
	db := publishedPractice(t, "practice-ja")
	var collect, grade json.RawMessage
	readContract(t, "collect-ja", &collect)
	readContract(t, "grade-ja", &grade)
	want, err := wire.DecodeEvent(grade)
	if err != nil {
		t.Fatal(err)
	}
	invalid := strings.Replace(string(grade), "LEARNING_1", "REVIEW", 1)
	if err := StoreEvent(ctx, db, want.ID, invalid); !errors.Is(err, ErrInvalidEvent) {
		t.Fatalf("Again cannot graduate a card: %v", err)
	}
	// A grade can be delivered before the collection, then replayed after a lost ACK.
	for _, payload := range []json.RawMessage{grade, collect, grade} {
		e, err := wire.DecodeEvent(payload)
		if err != nil {
			t.Fatal(err)
		}
		if err := StoreEvent(ctx, db, e.ID, string(payload)); err != nil {
			t.Fatal(err)
		}
	}
	var events []wire.Event
	err = Restore(ctx, db, func(line []byte) error {
		var row struct{ Event json.RawMessage }
		if err := json.Unmarshal(line, &row); err != nil || row.Event == nil {
			return err
		}
		e, err := wire.DecodeEvent(row.Event)
		events = append(events, e)
		return err
	})
	if err != nil || len(events) != 2 || events[0].Kind != "collect" || events[0].Memory.Phase != nil {
		t.Fatalf("restored events: %+v, %v", events, err)
	}
	if !reflect.DeepEqual(events[1].Memory, want.Memory) {
		t.Fatalf("restored memory: %+v, want %+v", events[1].Memory, want.Memory)
	}
}

func TestRestoreOrder(t *testing.T) {
	db := publishedPractice(t, "practice")
	if _, err := db.Exec("UPDATE outbox SET acked_at=1"); err != nil {
		t.Fatal(err)
	}
	first, second := strings.Repeat("f", 32), strings.Repeat("1", 32)
	storeSetting(t, db, "last", first, 2, 500)
	storeSetting(t, db, "start", first, 1, 600)
	storeSetting(t, db, "new-phone", second, 1, 1)
	storeSetting(t, db, "legacy-b", "", 0, 6)
	storeSetting(t, db, "legacy-a", "", 0, 5)
	var ids []string
	err := Restore(t.Context(), db, func(line []byte) error {
		var row struct {
			Practice *wire.Practice
			Event    *wire.Event
		}
		if line[len(line)-1] != '\n' || strings.Count(string(line), "\n") != 1 {
			t.Fatal("invalid NDJSON line")
		}
		if err := json.Unmarshal(line, &row); err != nil {
			return err
		}
		if row.Practice != nil {
			ids = append(ids, row.Practice.ID)
			// Network publication cannot lock SQLite or include later arrivals.
			storeSetting(t, db, "after-snapshot", second, 2, 3)
		} else {
			ids = append(ids, row.Event.ID)
		}
		return nil
	})
	if err != nil || !slices.Equal(ids, []string{"en-train", "legacy-a", "legacy-b", "start", "last", "new-phone"}) {
		t.Fatal(ids, err)
	}
}

func TestRestoreWaitsForCompleteStream(t *testing.T) {
	db := publishedPractice(t, "practice")
	stream := strings.Repeat("a", 32)
	storeSetting(t, db, "second", stream, 2, 1)
	emit := func([]byte) error { return nil }
	if Restore(t.Context(), db, emit) == nil {
		t.Fatal("published before first event arrived")
	}
	storeSetting(t, db, "first", stream, 1, 1)
	if err := Restore(t.Context(), db, emit); err != nil {
		t.Fatal(err)
	}
	storeSetting(t, db, "duplicate", stream, 2, 2)
	if Restore(t.Context(), db, emit) == nil {
		t.Fatal("accepted duplicate sequence")
	}
}
