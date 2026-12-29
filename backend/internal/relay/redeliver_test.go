//go:build e2e

package relay

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func testPracticeVersions(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	db := testDB(t)
	r, closeClient, err := connect(ctx, db, project, fmt.Sprintf("versions-%d", time.Now().UnixNano()))
	check(t, err)
	defer closeClient()
	var p wire.Practice
	fixture(t, "contracts/practice-ja-v2.json", &p)
	check(t, publication.Save(ctx, db, p))
	pending, err := delivery.NextPendingPractice(ctx, db, "")
	check(t, err)
	check(t, r.send(ctx, true))
	ref := r.user.Collection("practices").Doc(p.ID)
	assertPending := func() {
		t.Helper()
		doc, err := ref.Get(ctx)
		check(t, err)
		msg, ok := readEnvelope(doc.Data(), wire.AlignedVersion)
		if !ok || msg.Acked || msg.Payload != pending.Payload {
			t.Fatal("lost pending v2 practice or changed payload")
		}
	}
	assertPending()
	_, err = ref.Update(ctx, []firestore.Update{{Path: "acked", Value: true}, {Path: "version", Value: wire.Version}})
	check(t, err)
	if err := r.send(ctx, true); err == nil {
		t.Fatal("accepted v1 ACK for v2 payload")
	}
	_, err = ref.Update(ctx, []firestore.Update{{Path: "version", Value: wire.AlignedVersion}})
	check(t, err)
	check(t, r.send(ctx, true))
	_, err = ref.Update(ctx, []firestore.Update{{Path: "version", Value: wire.Version}})
	check(t, err)
	before := time.Now().Add(time.Hour)
	check(t, r.prune(ctx, before))
	if result, err := r.redeliverUnread(ctx); err == nil || result.Requeued != 0 {
		t.Fatalf("released or recreated mismatched v1 ACK: %+v %v", result, err)
	}
	_, err = ref.Update(ctx, []firestore.Update{{Path: "version", Value: wire.AlignedVersion}})
	check(t, err)
	check(t, r.prune(ctx, before))
	if _, err := ref.Get(ctx); status.Code(err) != codes.NotFound {
		t.Fatal("matching v2 ACK was not pruned", err)
	}
	result, err := r.redeliverUnread(ctx)
	check(t, err)
	if result.Restored != 1 {
		t.Fatal("v2 practice was not restored", result)
	}
	assertPending()
}

func testRedelivery(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	db := testDB(t)
	uid := fmt.Sprintf("recovery-%d", time.Now().UnixNano())
	r, closeClient, err := connect(ctx, db, project, uid)
	check(t, err)
	defer closeClient()
	var base wire.Practice
	fixture(t, "contracts/practice.json", &base)
	ids := []string{"released", "restored", "pending", "mismatch", "opened", "retry", "unsent"}
	for i, id := range ids {
		p := practiceWithID(base, id)
		p.Lines[0].Text += fmt.Sprintf(" %d", i)
		check(t, publication.Save(ctx, db, p))
	}
	if r.notifyProject != "" {
		t.Fatal("emulator would send live FCM notifications")
	}
	t.Run("offline", func(t *testing.T) {
		t.Setenv("FIRESTORE_EMULATOR_HOST", "127.0.0.1:0")
		offline, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		defer cancel()
		if Sync(offline, db, project, uid) == nil {
			t.Fatal("offline sync reported success")
		}
		var pending int
		check(t, db.QueryRow("SELECT count(*) FROM outbox WHERE acked_at IS NULL").Scan(&pending))
		if pending != len(ids) {
			t.Fatal("offline sync lost pending deliveries", pending)
		}
	})
	check(t, r.send(ctx, true))
	for _, id := range ids[:6] {
		ref := r.user.Collection("practices").Doc(id)
		_, err := ref.Update(ctx, []firestore.Update{{Path: "acked", Value: true}})
		check(t, err)
	}
	// The remote ACK is the only evidence of receipt until the PC reads it.
	check(t, r.prune(ctx, time.Now().Add(time.Hour)))
	check(t, r.send(ctx, true))
	ref := func(id string) *firestore.DocumentRef { return r.user.Collection("practices").Doc(id) }
	_, err = ref("restored").Delete(ctx)
	check(t, err)
	_, err = ref("pending").Update(ctx, []firestore.Update{{Path: "acked", Value: false}})
	check(t, err)
	_, err = ref("mismatch").Update(ctx, []firestore.Update{{Path: "payload", Value: "different"}})
	check(t, err)
	_, err = ref("extra-field").Create(ctx, map[string]any{"version": wire.Version, "payload": "same", "acked": true, "extra": true})
	check(t, err)
	if _, err := r.releaseForRedelivery(ctx, "extra-field", envelope{Version: wire.Version, Payload: "same"}); err == nil {
		t.Fatal("accepted an unrecognized remote envelope")
	}
	extra, err := ref("extra-field").Get(ctx)
	check(t, err)
	if extra.Data()["acked"] != true {
		t.Fatal("modified an unrecognized remote envelope")
	}
	var event wire.Event
	fixture(t, "contracts/event.json", &event)
	event.PracticeID, event.Progress.PracticeID = "opened", "opened"
	opened, err := json.Marshal(event)
	check(t, err)
	check(t, delivery.StoreEvent(ctx, db, event.ID, string(opened)))

	// Fail the local update after the remote ACK was released. A repeat must
	// resume from the matching pending document without replacing its payload.
	_, err = db.ExecContext(ctx, `CREATE TRIGGER fail_requeue BEFORE UPDATE ON outbox
		WHEN OLD.id='retry' AND NEW.acked_at IS NULL BEGIN SELECT RAISE(FAIL,'interrupted'); END`)
	check(t, err)
	if _, err := RedeliverUnread(ctx, db, project, "wrong-owner"); err == nil {
		t.Fatal("recovery accepted a different owner")
	}
	result, err := RedeliverUnread(ctx, db, project, uid)
	if err == nil || result != (RedeliveryResult{Requeued: 3, Restored: 1, Released: 1, AlreadyPending: 1}) {
		t.Fatalf("partial recovery: %+v %v", result, err)
	}
	_, err = db.ExecContext(ctx, "DROP TRIGGER fail_requeue")
	check(t, err)
	result, err = RedeliverUnread(ctx, db, project, uid)
	if err == nil || result != (RedeliveryResult{Requeued: 1, AlreadyPending: 1}) {
		t.Fatalf("resumed recovery: %+v %v", result, err)
	}
	for _, id := range []string{"released", "restored", "pending", "retry"} {
		doc, err := ref(id).Get(ctx)
		check(t, err)
		msg, ok := readEnvelope(doc.Data(), wire.Version)
		var payload string
		var ack *int64
		check(t, db.QueryRowContext(ctx, "SELECT payload,acked_at FROM outbox WHERE id=?", id).Scan(&payload, &ack))
		if !ok || msg.Acked || msg.Payload != payload || ack != nil {
			t.Fatalf("lost immutable pending state for %s", id)
		}
	}
	for _, id := range []string{"opened", "mismatch"} {
		var ack int64
		check(t, db.QueryRowContext(ctx, "SELECT acked_at FROM outbox WHERE id=?", id).Scan(&ack))
		if ack <= 0 {
			t.Fatal("changed ineligible entry", id)
		}
	}
	doc, err := ref("mismatch").Get(ctx)
	check(t, err)
	if doc.Data()["payload"] != "different" || doc.Data()["acked"] != true {
		t.Fatal("overwrote conflicting remote document")
	}
	// Sending alone cannot clear the new local pending state.
	check(t, r.send(ctx, true))
	var pending int
	check(t, db.QueryRowContext(ctx, "SELECT count(*) FROM outbox WHERE acked_at IS NULL").Scan(&pending))
	if pending != 5 { // four recovered entries plus the originally unsent entry
		t.Fatalf("pending before ACK=%d", pending)
	}
	for _, id := range []string{"released", "restored", "pending", "retry", "unsent"} {
		_, err := ref(id).Update(ctx, []firestore.Update{{Path: "acked", Value: true}})
		check(t, err)
	}
	check(t, r.send(ctx, true))
	check(t, db.QueryRowContext(ctx, "SELECT count(*) FROM outbox WHERE acked_at IS NULL").Scan(&pending))
	if pending != 0 {
		t.Fatal("fresh ACK did not complete delivery")
	}
}
