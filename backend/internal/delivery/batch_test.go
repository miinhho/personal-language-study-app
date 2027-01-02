package delivery

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

const testStream = "0123456789abcdef0123456789abcdef"

type transfer struct{ id, payload, digest string }

func queued(t *testing.T, n int, events []wire.Event, activity map[string]int64) transfer {
	t.Helper()
	if events == nil {
		events = []wire.Event{}
	}
	if activity == nil {
		activity = map[string]int64{}
	}
	body, err := json.Marshal(map[string]any{"stream": testStream, "batchNo": n, "records": events, "activityMax": activity})
	if err != nil {
		t.Fatal(err)
	}
	return transfer{fmt.Sprintf("%s-%d", testStream, n), string(body), fmt.Sprintf("%x", sha256.Sum256(body))}
}

func (in transfer) send(t *testing.T, db *sql.DB, want error) {
	t.Helper()
	if err := StoreBatch(t.Context(), db, in.id, in.payload, in.digest); !errors.Is(err, want) {
		t.Fatalf("batch %s, got %v, want %v", in.id, err, want)
	}
}

func sequenced(t *testing.T, name string, n int64) wire.Event {
	t.Helper()
	var e wire.Event
	readContract(t, name, &e)
	e.Stream = new(testStream)
	e.Sequence = &n
	return e
}

func TestBatchPreservesRestoreOrderAcrossGapsAndActivityOnlyDeliveries(t *testing.T) {
	ctx := t.Context()
	db := publishedPractice(t, "practice-ja")
	collect := sequenced(t, "collect-ja", 1)
	grade := sequenced(t, "grade-ja", 2)
	first := queued(t, 1, []wire.Event{collect}, nil)
	second := queued(t, 2, nil, map[string]int64{collect.PracticeID: grade.At + 1000})
	third := queued(t, 3, []wire.Event{grade}, nil)
	third.send(t, db, ErrBatchGap)
	first.send(t, db, nil)
	first.send(t, db, nil)
	body, err := json.Marshal(grade)
	if err != nil {
		t.Fatal(err)
	}
	if err := StoreEvent(ctx, db, grade.ID, string(body)); !errors.Is(err, ErrInvalidEvent) {
		t.Fatal("legacy event entered a batch stream", err)
	}
	if n, digest, err := BatchHead(ctx, db, testStream); n != 1 || digest != first.digest || err != nil {
		t.Fatal(n, digest, err)
	}
	if err := Restore(ctx, db, func([]byte) error { t.Fatal("emitted before gap was filled"); return nil }); !errors.Is(err, ErrIncompleteRestore) {
		t.Fatal(err)
	}
	second.send(t, db, nil)
	third.send(t, db, nil)
	third.send(t, db, nil)
	if err := CheckBatchGaps(ctx, db); err != nil {
		t.Fatal(err)
	}
	if n, digest, err := BatchHead(ctx, db, testStream); n != 3 || digest != third.digest || err != nil {
		t.Fatal(n, digest, err)
	}
	var kinds []string
	err = Restore(ctx, db, func(row []byte) error {
		var rec struct{ Event *wire.Event }
		if err := json.Unmarshal(row, &rec); err != nil {
			return err
		}
		if rec.Event != nil {
			kinds = append(kinds, rec.Event.Kind)
		}
		return nil
	})
	if err != nil || !slices.Equal(kinds, []string{"collect", "grade"}) {
		t.Fatal(kinds, err)
	}
}

func TestBatchRejectsInvalidRecordWithoutCommittingEarlierChanges(t *testing.T) {
	ctx := t.Context()
	db := publishedPractice(t, "practice")
	first := sequenced(t, "event", 1)
	second := sequenced(t, "completion", 2)
	bad := second
	bad.Progress = new(*second.Progress)
	bad.Progress.Offset = 999999
	queued(t, 1, []wire.Event{first, bad}, nil).send(t, db, ErrInvalidEvent)
	queued(t, 1, []wire.Event{first}, map[string]int64{"unknown": first.At}).send(t, db, ErrInvalidEvent)
	queued(t, 1, []wire.Event{second}, nil).send(t, db, ErrInvalidEvent)
	if n, err := learner.Unread(ctx, db, "en"); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	good := queued(t, 1, []wire.Event{first, second}, nil)
	badDigest := good
	badDigest.digest = first.ID
	badDigest.send(t, db, ErrInvalidEvent)
	good.send(t, db, nil)
	if n, err := learner.Unread(ctx, db, "en"); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	queued(t, 1, []wire.Event{first}, nil).send(t, db, ErrInvalidEvent)
	first.Sequence = new(int64(3))
	queued(t, 2, []wire.Event{first}, nil).send(t, db, ErrInvalidEvent)
}

func TestBatchRequiresReplayableCollections(t *testing.T) {
	db := publishedPractice(t, "practice-ja")
	collect := sequenced(t, "collect-ja", 1)
	grade := sequenced(t, "grade-ja", 2)
	pregraded := collect
	pregraded.Memory = grade.Memory
	queued(t, 1, []wire.Event{pregraded}, nil).send(t, db, ErrInvalidEvent)
	queued(t, 1, []wire.Event{collect, grade}, nil).send(t, db, nil)

	next := sequenced(t, "collect-ja", 3)
	next.ID = "second-source"
	next.Memory = grade.Memory
	queued(t, 2, []wire.Event{next}, nil).send(t, db, ErrInvalidEvent)
	var p wire.Practice
	readContract(t, "practice-ja", &p)
	p.ID = "another-train"
	p.Lines[0].Text += "！"
	if err := publication.Save(t.Context(), db, p); err != nil {
		t.Fatal(err)
	}
	next.PracticeID = p.ID
	next.Source.PracticeID = p.ID
	duplicate := next
	duplicate.WordID = "another-word"
	duplicate.Memory = new(*collect.Memory)
	duplicate.Memory.WordID = duplicate.WordID
	queued(t, 2, []wire.Event{duplicate}, nil).send(t, db, ErrInvalidEvent)
	stale := next
	stale.Memory = collect.Memory
	queued(t, 2, []wire.Event{stale}, nil).send(t, db, ErrInvalidEvent)
	queued(t, 2, []wire.Event{next}, nil).send(t, db, nil)
}

func TestTextbookWordAndKanjiRoundTripIndependently(t *testing.T) {
	t.Run("with meaning", func(t *testing.T) { checkKanjiHistory(t, false) })
	t.Run("reading only", func(t *testing.T) { checkKanjiHistory(t, true) })
}

func checkKanjiHistory(t *testing.T, readingOnly bool) {
	db := publishedPractice(t, "practice-ja")
	character := sequenced(t, "collect-kanji", 1)
	if readingOnly {
		character.Kanji.Meaning = ""
	}
	word := sequenced(t, "collect-kanji", 2)
	word.ID, word.WordID, word.Memory.WordID, word.Kanji = "student-collect", "student", "student", nil
	grade := sequenced(t, "grade-ja", 3)
	grade.WordID, grade.Memory.WordID = character.WordID, character.WordID

	forged := sequenced(t, "collect-kanji", 1)
	forged.Kanji.Glyph = "本"
	queued(t, 1, []wire.Event{forged}, nil).send(t, db, ErrInvalidEvent)
	forged = sequenced(t, "collect-kanji", 1)
	forged.Source.Usage.Meaning = "다른 뜻"
	queued(t, 1, []wire.Event{forged}, nil).send(t, db, ErrInvalidEvent)
	saved := queued(t, 1, []wire.Event{character, word, grade}, nil)
	saved.send(t, db, nil)
	saved.send(t, db, nil)
	duplicate := sequenced(t, "collect-kanji", 4)
	duplicate.ID, duplicate.WordID, duplicate.Memory.WordID = "second-save", "second", "second"
	queued(t, 2, []wire.Event{duplicate}, nil).send(t, db, ErrInvalidEvent)
	var restored []wire.Event
	err := Restore(t.Context(), db, func(line []byte) error {
		var entry struct{ Event *wire.Event }
		if err := json.Unmarshal(line, &entry); err != nil {
			return err
		}
		if entry.Event != nil {
			restored = append(restored, *entry.Event)
		}
		return nil
	})
	if err != nil || len(restored) != 3 || restored[0].Kanji == nil || *restored[0].Kanji != *character.Kanji ||
		*restored[0].Source != *word.Source || restored[1].Kanji != nil || restored[2].WordID != character.WordID {
		t.Fatalf("restored events: %#v, %v", restored, err)
	}
}

func TestBatchRequiresActiveFolderAndMembership(t *testing.T) {
	db := publishedPractice(t, "practice-ja")
	collect := sequenced(t, "collect-ja", 1)
	create := wire.Event{ID: "create", Stream: collect.Stream, Sequence: new(int64(2)), Lang: collect.Lang,
		Kind: "folder", At: collect.At, Day: collect.Day, Folder: &wire.Folder{ID: "one", Name: "Saved", WordIDs: []string{collect.WordID}}}
	remove := wire.Event{ID: "remove", Stream: collect.Stream, Sequence: new(int64(3)), Lang: collect.Lang,
		Kind: "removeMember", At: collect.At, Day: collect.Day, FolderID: "one", WordID: collect.WordID}
	queued(t, 1, []wire.Event{collect, create, remove}, nil).send(t, db, nil)
	remove.ID = "again"
	remove.Sequence = new(int64(4))
	queued(t, 2, []wire.Event{remove}, nil).send(t, db, ErrInvalidEvent)
	create.ID = "create-again"
	create.Folder.ID = "two"
	create.Sequence = new(int64(4))
	queued(t, 2, []wire.Event{create}, nil).send(t, db, ErrInvalidEvent)
	drop := remove
	drop.Kind = "deleteFolder"
	drop.WordID = ""
	create.Sequence = new(int64(5))
	queued(t, 2, []wire.Event{drop, create}, nil).send(t, db, nil)
}

func TestRecoverAfterOlderPCSnapshot(t *testing.T) {
	ctx := t.Context()
	db := publishedPractice(t, "practice")
	var live string
	if err := db.QueryRow("SELECT file FROM pragma_database_list WHERE name='main'").Scan(&live); err != nil {
		t.Fatal(err)
	}
	var sends []transfer
	for n := 1; n <= 11; n++ {
		setting := sequenced(t, "generation", int64(n))
		setting.ID = fmt.Sprintf("setting-%d", n)
		sends = append(sends, queued(t, n, []wire.Event{setting}, nil))
	}
	before := filepath.Join(t.TempDir(), "eight.sqlite")
	for i, in := range sends[:10] {
		in.send(t, db, nil)
		if i == 7 {
			if err := database.Backup(ctx, live, before); err != nil {
				t.Fatal(err)
			}
		}
	}
	after := filepath.Join(t.TempDir(), "restore.sqlite")
	if err := database.Restore(ctx, before, after); err != nil {
		t.Fatal(err)
	}
	reopen := func() *sql.DB {
		d, err := database.Open(ctx, after)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { d.Close() })
		return d
	}
	restored := reopen()
	var guard int
	if err := restored.QueryRow("SELECT singleton FROM pc_restore_guard").Scan(&guard); err != nil || guard != 1 {
		t.Fatal(guard, err)
	}
	if stream, err := LatestBatchStream(ctx, restored); err != nil || stream != testStream {
		t.Fatal(stream, err)
	}
	if n, digest, err := BatchHead(ctx, restored, testStream); err != nil || n != 8 || digest != sends[7].digest {
		t.Fatal(n, digest, err)
	}
	sends[10].send(t, restored, ErrBatchGap)
	sends[8].send(t, restored, nil)
	if err := restored.Close(); err != nil {
		t.Fatal(err)
	}
	restored = reopen()
	for _, in := range sends[8:] {
		in.send(t, restored, nil)
	}
	var count int
	if err := restored.QueryRow("SELECT count(*) FROM events WHERE kind='generation'").Scan(&count); err != nil || count != 11 {
		t.Fatal(count, err)
	}
	if n, digest, err := BatchHead(ctx, restored, testStream); err != nil || n != 11 || digest != sends[10].digest {
		t.Fatal(n, digest, err)
	}
}

func TestInterestCombinesOldEventsAndSummariesBeforeChoosingLatest24Practices(t *testing.T) {
	ctx := t.Context()
	db := publishedPractice(t, "practice")
	var p wire.Practice
	readContract(t, "practice", &p)
	p.Lines[0].Chunks = nil
	for n := 1; n <= 25; n++ {
		p.ID = fmt.Sprintf("p-%d", n)
		p.CreatedAt++
		p.Lines[1].Text = fmt.Sprintf("If we hurry %d.", n)
		if n > 13 {
			p.Category = "shopping"
		}
		if err := publication.Save(ctx, db, p); err != nil {
			t.Fatal(err)
		}
		e := wire.Event{ID: p.ID, PracticeID: p.ID, Kind: "play", Lang: p.Lang, At: int64(n), Day: "2026-12-30", Progress: &wire.Progress{PracticeID: p.ID}}
		body, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		if err := StoreEvent(ctx, db, e.ID, string(body)); err != nil {
			t.Fatal(err)
		}
	}
	interest := func(want string) {
		t.Helper()
		h, err := learner.ExposureHistory(ctx, db, "en")
		if err != nil || h.Interest != want {
			t.Fatal(h.Interest, err)
		}
	}
	// Ignoring the 24-practice window would let the first category win 13:12.
	interest("shopping")
	queued(t, 1, nil, map[string]int64{"p-1": 26}).send(t, db, nil)
	queued(t, 2, nil, map[string]int64{"p-1": 1}).send(t, db, nil)
	interest("여행·이동")
	if unread, err := learner.Unread(ctx, db, "en"); err != nil || unread != 26 {
		t.Fatal(unread, err)
	}
}
