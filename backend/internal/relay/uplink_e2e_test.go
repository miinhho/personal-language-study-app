//go:build e2e

package relay

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func testUplink(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	db := testDB(t)
	r, closeClient, err := connect(ctx, db, project, fmt.Sprintf("uplink-%d", time.Now().UnixNano()))
	check(t, err)
	defer closeClient()
	const stream = "1234567890abcdef1234567890abcdef"
	post := func(n int, multipart bool) *firestore.DocumentRef {
		ref := r.user.Collection(uplinkCollection).Doc(fmt.Sprintf("%s-%d", stream, n))
		body := fmt.Sprintf(`{"stream":%q,"batchNo":%d,"records":[{"id":"event-%d","kind":"generation","lang":"en","at":1798156800000,"day":"2026-12-25","generation":{"daily":0,"unreadLimit":20},"stream":%q,"sequence":%d}],"activityMax":{}}`, stream, n, n, stream, n)
		// Pad with JSON whitespace so a valid batch spans two parts.
		if multipart {
			body = strings.Repeat(" ", transferPartBytes) + body
		}
		fields := map[string]any{"version": 2, "acked": false, "digest": fmt.Sprintf("%x", sha256.Sum256([]byte(body)))}
		if multipart {
			fields["count"] = 2
			for i, part := range []string{body[:transferPartBytes], body[transferPartBytes:]} {
				_, err := ref.Collection("parts").Doc(fmt.Sprint(i)).Create(ctx, map[string]any{"data": []byte(part)})
				check(t, err)
			}
		} else {
			fields["payload"] = body
		}
		_, err := ref.Create(ctx, fields)
		check(t, err)
		return ref
	}
	second := post(2, true)
	if err := r.pull(ctx); !errors.Is(err, delivery.ErrBatchGap) {
		t.Fatalf("unnoticed gap: %v", err)
	}
	doc, err := second.Get(ctx)
	check(t, err)
	if doc.Data()["acked"] != false {
		t.Fatal("confirmed an out-of-order batch")
	}
	// A live listener first encounters the gap; the later predecessor must
	// trigger its ACK without another sync.
	receive := r.batchReceiver()
	check(t, receive(ctx, doc))
	first := post(1, false)
	doc, err = first.Get(ctx)
	check(t, err)
	check(t, receive(ctx, doc))
	check(t, delivery.CheckBatchGaps(ctx, db))
	for _, ref := range []*firestore.DocumentRef{first, second} {
		ack, err := ref.Get(ctx)
		check(t, err)
		fields := ack.Data()
		if len(fields) != 4 || fields["acked"] != true || fields["ackedAt"] == nil || fields["digest"] == nil {
			t.Fatal(fields)
		}
		parts, err := ref.Collection("parts").Documents(ctx).GetAll()
		check(t, err)
		if len(parts) != 0 {
			t.Fatal("received parts retained")
		}
	}
	_, err = r.expireReceipts(ctx, uplinkCollection, time.Now().Add(-ackRetention), "")
	check(t, err)
	_, err = second.Get(ctx)
	check(t, err)
	_, err = r.expireReceipts(ctx, uplinkCollection, time.Now().Add(time.Hour), "")
	check(t, err)
	if _, err = second.Get(ctx); status.Code(err) != codes.NotFound {
		t.Fatal("expired ACK not removed", err)
	}
	post(2, true)
	check(t, r.pull(ctx))
	var count int
	check(t, db.QueryRowContext(ctx, "SELECT count(*) FROM events").Scan(&count))
	if count != 2 {
		t.Fatal("lost or duplicated records", count)
	}

	for _, version := range []int{1, 2} {
		request := r.user.Collection("restores").Doc(fmt.Sprintf("%032x", version))
		_, err = request.Create(ctx, map[string]any{"version": version, "status": "requested", "requestedAt": firestore.ServerTimestamp})
		check(t, err)
		doc, err := request.Get(ctx)
		check(t, err)
		err = r.restore(ctx, doc, func() error { return r.pull(ctx) })
		if version == 1 && (!errors.Is(err, delivery.ErrIncompleteRestore) || !errors.Is(err, delivery.ErrLegacyRestore)) {
			t.Fatal("legacy restore did not report unavailable", err)
		}
		if version == 2 {
			check(t, err)
		}
		doc, err = request.Get(ctx)
		check(t, err)
		if version == 1 && (doc.Data()["status"] != "requested" || doc.Data()["issue"] != "incomplete") || version == 2 && doc.Data()["status"] != "ready" {
			t.Fatal(doc.Data())
		}
	}

	// No later message exists to expose this missing part as a sequence gap.
	// The generation worker ignores ErrInvalidEvent for legacy records only.
	last := post(3, true)
	tail := last.Collection("parts").Doc("1")
	saved, err := tail.Get(ctx)
	check(t, err)
	_, err = tail.Delete(ctx)
	check(t, err)
	assertRejected := func() {
		t.Helper()
		if err := r.pull(ctx); !errors.Is(err, delivery.ErrIncompleteRestore) || errors.Is(err, delivery.ErrInvalidEvent) {
			t.Fatal("invalid final batch did not block generation", err)
		}
		doc, err := last.Get(ctx)
		check(t, err)
		if doc.Data()["acked"] != false {
			t.Fatal("confirmed an invalid batch")
		}
		var stored bool
		check(t, db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM uplink_batches WHERE stream=? AND batch_no=3)
			OR EXISTS(SELECT 1 FROM events WHERE id='event-3')`, stream).Scan(&stored))
		if stored {
			t.Fatal("stored an invalid batch or its event")
		}
	}
	assertRejected()

	// Move one space into the final part without changing the bytes or digest.
	_, err = last.Collection("parts").Doc("0").Set(ctx, map[string]any{"data": []byte(strings.Repeat(" ", transferPartBytes-1))})
	check(t, err)
	_, err = tail.Create(ctx, map[string]any{"data": append([]byte(" "), saved.Data()["data"].([]byte)...)})
	check(t, err)
	assertRejected()
}
