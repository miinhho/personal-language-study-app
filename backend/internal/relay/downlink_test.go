package relay

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestDownlinkPreservesUTF8BytesAcrossPartBoundary(t *testing.T) {
	payload := strings.Repeat("a", transferPartBytes-1) + "夕方"
	body, parts := downlinkBody("practice", envelope{Version: 2, Payload: payload})
	if body["payload"] != nil || body["count"] != int64(2) || len(parts) != 2 || len(parts[0]) != transferPartBytes ||
		string(bytes.Join(parts, nil)) != payload || body["digest"] != practiceDigest(payload) {
		t.Fatal("split changed payload or part layout")
	}
}

func TestDownlinkReceiptIsBoundToAttemptAcrossCrashAndRedelivery(t *testing.T) {
	ctx := t.Context()
	db := testDB(t)
	r := relay{db: db}
	var p wire.Practice
	fixture(t, "contracts/practice-ja-v2.json", &p)
	check(t, publication.Save(ctx, db, p))
	item, err := delivery.NextPendingPractice(ctx, db, "")
	check(t, err)
	id, fresh, err := r.routePractice(ctx, item, func() (bool, error) { return true, nil })
	check(t, err)
	if id == "" || !fresh {
		t.Fatal("new practice must have its own delivery ID")
	}
	// Crash before publishing. Even a changed remote setting must not select
	// a different route once the outgoing identity has been committed.
	retry, fresh, err := r.routePractice(ctx, item, nil)
	check(t, err)
	if retry != id || fresh {
		t.Fatal("in-flight route was not retained")
	}
	ack := map[string]any{"acked": true, "version": int64(2), "digest": "bad", "ackedAt": time.Now()}
	if accepted, err := r.confirmDownlink(ctx, id, ack); accepted || !errors.Is(err, errInvalidDownlinkACK) {
		t.Fatal(accepted, err)
	}
	ack["digest"] = practiceDigest(item.Payload)
	_, err = db.Exec("CREATE TRIGGER refuse_ack BEFORE UPDATE ON outbox BEGIN SELECT RAISE(ABORT,'unavailable'); END")
	check(t, err)
	if accepted, err := r.confirmDownlink(ctx, id, ack); accepted || err == nil {
		t.Fatal("approved deletion before commit", accepted, err)
	}
	_, err = db.Exec("DROP TRIGGER refuse_ack")
	check(t, err)
	for range 2 {
		accepted, err := r.confirmDownlink(ctx, id, ack)
		check(t, err)
		if !accepted {
			t.Fatal("must resume deletion after a crash")
		}
	}
	old, err := delivery.NextUnreadAcknowledged(ctx, db, "")
	check(t, err)
	if old == nil {
		t.Fatal("not acknowledged")
	}
	next, err := r.requeueDownlink(ctx, *old)
	check(t, err)
	if next == id {
		t.Fatal("reused old delivery ID")
	}
	if accepted, err := r.confirmDownlink(ctx, id, ack); accepted || err != nil {
		t.Fatal("accepted stale ACK", accepted, err)
	}
	pending, err := delivery.NextPendingPractice(ctx, db, "")
	check(t, err)
	if pending == nil || pending.Payload != item.Payload {
		t.Fatal("lost pending redelivery")
	}
}

func TestDownlinkKeepsLegacyAttempt(t *testing.T) {
	ctx := t.Context()
	db := testDB(t)
	var p wire.Practice
	fixture(t, "contracts/practice.json", &p)
	check(t, publication.Save(ctx, db, p))
	check(t, delivery.RecordAttempt(ctx, db, p.ID, time.Now(), time.Now(), false))
	item, err := delivery.NextPendingPractice(ctx, db, "")
	check(t, err)
	id, fresh, err := (relay{db: db}).routePractice(ctx, item, nil)
	check(t, err)
	if fresh || id != "" {
		t.Fatal("in-flight legacy practice changed transport")
	}
}
