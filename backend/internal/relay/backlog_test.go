//go:build e2e

package relay

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const project = "demo-study"

func TestEmulator(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") != "127.0.0.1:8080" {
		t.Fatal("local Firestore emulator required at 127.0.0.1:8080")
	}
	t.Setenv("STUDY_FCM", "1")
	t.Run("backlog", testBacklog)
	t.Run("maintenance", testMaintenance)
	t.Run("uplink", testUplink)
	t.Run("downlink", testDownlinkEmulator)
	t.Run("refresh", testRefresh)
	t.Run("redelivery", testRedelivery)
	t.Run("practiceVersions", testPracticeVersions)
	t.Run("restore", testRestore)
	t.Run("liveRestore", testLiveRestore)
}

// Publication must observe offline settings before a new plan is frozen,
// even when an event first arrived while SQLite was refusing writes.
func testRefresh(t *testing.T) {
	uid := fmt.Sprintf("refresh-%d", time.Now().UnixNano())
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	db := testDB(t)
	r, closeClient, err := connect(ctx, db, project, uid)
	check(t, err)
	defer closeClient()
	_, err = db.Exec("CREATE TRIGGER fail_event BEFORE INSERT ON events BEGIN SELECT RAISE(ABORT, 'cannot commit'); END")
	check(t, err)
	payload, err := os.ReadFile("../../../contracts/generation.json")
	check(t, err)
	e, err := wire.DecodeEvent(payload)
	check(t, err)
	ref := r.user.Collection("events").Doc(e.ID)
	_, err = ref.Create(ctx, envelope{Version: wire.AlignedVersion, Payload: string(payload)})
	check(t, err)
	if err := r.pull(ctx); !errors.Is(err, delivery.ErrInvalidEvent) {
		t.Fatal("v2 event should be rejected before storage", err)
	}
	_, err = ref.Update(ctx, []firestore.Update{{Path: "version", Value: wire.Version}})
	check(t, err)

	ready := make(chan func() error, 1)
	done := make(chan error, 1)
	go func() {
		done <- RunWithWorker(ctx, db, project, uid, func(ctx context.Context, refresh func() error) {
			ready <- refresh
			<-ctx.Done()
		})
	}()
	var refresh func() error
	select {
	case refresh = <-ready:
	case err := <-done:
		t.Fatal(err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	defer func() {
		cancel()
		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Errorf("shutdown: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("reader or worker did not stop")
		}
	}()
	if err := refresh(); err == nil {
		t.Fatal("failed event commit unblocked planning")
	}
	_, err = db.Exec("DROP TRIGGER fail_event")
	check(t, err)
	check(t, refresh())
	today, _, _, err := publication.Settings(ctx, db, e.Lang, "2026-12-26")
	check(t, err)
	doc, err := ref.Get(ctx)
	check(t, err)
	if today != *e.Generation || doc.Data()["acked"] != true {
		t.Fatalf("planning unblocked before durable settings and ACK: %+v", today)
	}
}

func practiceWithID(p wire.Practice, id string) wire.Practice {
	p.ID = id
	p.Lines = append([]wire.Line(nil), p.Lines...)
	for i := range p.Lines {
		p.Lines[i].Chunks = append([]wire.Usage(nil), p.Lines[i].Chunks...)
		for j := range p.Lines[i].Chunks {
			c := &p.Lines[i].Chunks[j]
			c.Sense = wire.ChunkSense(id, i, c.Start, c.End)
		}
	}
	return p
}

func testBacklog(t *testing.T) {
	uid := fmt.Sprintf("backlog-%d", time.Now().UnixNano())
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	db := testDB(t)
	r, closeClient, err := connect(ctx, db, project, uid)
	check(t, err)
	defer closeClient()
	if r.notifyProject != "" {
		t.Fatal("emulator would send live FCM notifications")
	}

	var p wire.Practice
	fixture(t, "contracts/practice.json", &p)
	for i := range batchSize + 2 {
		p = practiceWithID(p, fmt.Sprintf("item-%03d", i))
		p.Lines[1].Text = fmt.Sprintf("Let's catch train %d.", i)
		check(t, publication.Save(ctx, db, p))
	}
	// Even a due retry must yield to work with an earlier next_attempt.
	_, err = db.Exec("UPDATE outbox SET next_attempt=1 WHERE id='item-000'")
	check(t, err)
	check(t, r.send(ctx, false))
	var attempted, first int
	check(t, db.QueryRow("SELECT sum(attempts),sum(attempts*(id='item-000')) FROM outbox").Scan(&attempted, &first))
	if attempted != batchSize || first != 0 {
		t.Fatalf("first pass attempted %d rows, including %d delayed retries", attempted, first)
	}
	check(t, r.send(ctx, false))
	check(t, db.QueryRow("SELECT count(*) FROM outbox WHERE attempts=1").Scan(&attempted))
	if attempted != batchSize+2 {
		t.Fatal("automatic retry skipped or repeated a delivery", attempted)
	}

	events := r.user.Collection("events")
	var e wire.Event
	fixture(t, "contracts/event.json", &e)
	e.PracticeID, e.Progress.PracticeID = p.ID, p.ID
	post := func(i int) *firestore.DocumentRef {
		e.ID = fmt.Sprintf("open-%03d", i)
		body, err := json.Marshal(e)
		check(t, err)
		ref := events.Doc(e.ID)
		_, err = ref.Create(ctx, envelope{Version: wire.Version, Payload: string(body)})
		check(t, err)
		return ref
	}
	// A DB interruption partway through the backlog must leave the rest
	// pending. After recovery the listener must reconnect without any new write.
	for i := range 2 * batchSize {
		post(i)
	}
	// A mismatched document ID must neither be acknowledged nor block valid events.
	body, err := json.Marshal(e)
	check(t, err)
	invalid := events.Doc("invalid")
	_, err = invalid.Create(ctx, envelope{Version: wire.Version, Payload: string(body)})
	check(t, err)
	// RAISE(FAIL) keeps the marker inserted by the trigger but prevents the
	// event insert. Wait for that marker so recovery cannot race the failure.
	_, err = db.Exec(`CREATE TABLE interruption (id TEXT);
		CREATE TRIGGER stop_insert BEFORE INSERT ON events
		WHEN NEW.id='open-008' BEGIN
			INSERT INTO interruption VALUES(NEW.id);
			SELECT RAISE(FAIL, 'temporary failure');
		END`)
	check(t, err)
	serve, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- Run(serve, db, project, uid) }()
	waitACK := func(ref *firestore.DocumentRef) {
		t.Helper()
		for {
			doc, err := ref.Get(ctx)
			check(t, err)
			if doc.Data()["acked"] == true {
				return
			}
			select {
			case err := <-done:
				t.Fatal("service stopped before ACK", ref.ID, err)
			case <-time.After(50 * time.Millisecond):
			}
		}
	}
	waitACK(events.Doc("open-007"))
	for {
		var failed bool
		check(t, db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM interruption)").Scan(&failed))
		if failed {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	blocked, err := events.Doc("open-008").Get(ctx)
	check(t, err)
	if blocked.Data()["acked"] != false {
		t.Fatal("ACK before durable commit")
	}
	_, err = db.Exec("DROP TRIGGER stop_insert")
	check(t, err)
	waitACK(events.Doc(fmt.Sprintf("open-%03d", 2*batchSize-1)))
	tail := post(2 * batchSize)
	waitACK(tail)
	// Losing a previously committed ACK must not duplicate the event.
	_, err = tail.Update(ctx, []firestore.Update{{Path: "acked", Value: false}})
	check(t, err)
	waitACK(tail)
	rejected, err := invalid.Get(ctx)
	check(t, err)
	if rejected.Data()["acked"] != false {
		t.Fatal("ACK for mismatched event ID")
	}
	var count int
	check(t, db.QueryRow("SELECT count(*) FROM events").Scan(&count))
	if count != 2*batchSize+1 {
		t.Fatal("lost or duplicated events", count)
	}

	// Keep a full page of future-version records, but still clean up the
	// following pages. Resume from a cursor pointing at a deleted document.
	for i := range batchSize {
		_, err := events.Doc(fmt.Sprintf("open-%03d", i)).Update(ctx, []firestore.Update{{Path: "version", Value: 2}})
		check(t, err)
	}
	now := time.Now().Add(8 * 24 * time.Hour)
	cursors := make(map[string]cleanup)
	for page := range 3 {
		if page == 2 {
			// Simulate a service restart after deleting the cursor document.
			cursors = make(map[string]cleanup)
		}
		check(t, r.maintain(ctx, cursors, now))
		if _, err := tail.Get(ctx); page < 2 && err != nil {
			t.Fatal("cleanup exceeded page budget", err)
		} else if page == 2 && status.Code(err) != codes.NotFound {
			t.Fatal("expired ACK behind retained records was not pruned", err)
		}
	}
	if _, err := events.Doc("open-000").Get(ctx); err != nil || !cursors["events"].due.After(now) {
		t.Fatal("retained document or next scheduled pass missing", err)
	}
	// The emulator can cancel concurrent writes as a listener disconnects.
	// Finish cleanup with the pending-only subscription still active.
	stop()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("listener did not shut down after cancellation")
	}
}

// V1 reference sweep for upgrade and pre-existing redelivery tests.
func (r relay) prune(ctx context.Context, before time.Time) error {
	for _, name := range []string{"events", "practices"} {
		var after string
		for {
			next, err := r.prunePage(ctx, name, before, after)
			if err != nil {
				return err
			}
			if next == "" {
				break
			}
			after = next
		}
	}
	return nil
}
