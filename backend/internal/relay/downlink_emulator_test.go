//go:build e2e

package relay

import (
	"context"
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

func testDownlinkEmulator(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") != "127.0.0.1:8080" {
		t.Fatal("local Firestore emulator required at 127.0.0.1:8080")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	db := testDB(t)
	r, closeClient, err := connect(ctx, db, project, fmt.Sprintf("downlink-%d", time.Now().UnixNano()))
	check(t, err)
	defer closeClient()
	_, err = r.user.Collection("transport").Doc("current").Create(ctx, map[string]any{"version": 2, "active": true})
	check(t, err)
	var p wire.Practice
	fixture(t, "contracts/practice-ja-v2.json", &p)
	check(t, publication.Save(ctx, db, p))
	item, err := delivery.NextPendingPractice(ctx, db, "")
	check(t, err)
	check(t, r.send(ctx, false))
	collection := r.user.Collection("downlinkV2")
	one := func() *firestore.DocumentSnapshot {
		t.Helper()
		docs, err := collection.Documents(ctx).GetAll()
		check(t, err)
		if len(docs) != 1 || docs[0].Data()["practiceId"] != p.ID || docs[0].Data()["payload"] != item.Payload ||
			docs[0].Data()["practiceVersion"] != int64(2) || docs[0].Data()["acked"] != false {
			t.Fatal("expected one matching delivery")
		}
		return docs[0]
	}
	doc := one()
	_, err = doc.Ref.Delete(ctx)
	check(t, err)
	check(t, r.send(ctx, false))
	if _, err := doc.Ref.Get(ctx); status.Code(err) != codes.NotFound {
		t.Fatal("an automatic retry bypassed the retention delay", err)
	}
	check(t, r.send(ctx, true))
	if one().Ref.ID != doc.Ref.ID {
		t.Fatal("missing practice was not reissued under the same ID")
	}
	ack := map[string]any{"version": 2, "acked": true, "digest": "bad", "ackedAt": firestore.ServerTimestamp}
	_, err = doc.Ref.Set(ctx, ack)
	check(t, err)
	if err := r.send(ctx, true); err == nil {
		t.Fatal("missing error on digest conflict")
	}
	if pending, err := delivery.NextPendingPractice(ctx, db, ""); pending == nil || err != nil {
		t.Fatal("mismatched receipt confirmed a delivery", err)
	}
	ack["digest"] = practiceDigest(item.Payload)
	_, err = doc.Ref.Set(ctx, ack)
	check(t, err)
	check(t, r.send(ctx, true))
	if _, err := doc.Ref.Get(ctx); status.Code(err) != codes.NotFound {
		t.Fatal("successful receipt not removed", err)
	}

	result, err := r.redeliverUnread(ctx)
	check(t, err)
	if result.Requeued != 1 || result.Restored != 1 {
		t.Fatal(result)
	}
	next := one()
	if next.Ref.ID == doc.Ref.ID {
		t.Fatal("redelivery must use a fresh ID")
	}
	_, err = next.Ref.Set(ctx, ack)
	check(t, err)
	// Restart after the ACK was written. The initial snapshot must suffice;
	// no further change or periodic body fetch should be needed.
	check(t, r.listenDownlink(ctx))
	ok, err := delivery.HasAcknowledgedPractice(ctx, db, p.ID, item.Payload)
	check(t, err)
	if !ok {
		t.Fatal("restarted listener failed to confirm the practice")
	}
	if _, err := next.Ref.Get(ctx); status.Code(err) != codes.NotFound {
		t.Fatal("restarted listener left a receipt", err)
	}
}
