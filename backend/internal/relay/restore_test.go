//go:build e2e

package relay

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func testRestore(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	db := testDB(t)
	uid := fmt.Sprintf("restore-%d", time.Now().UnixNano())
	r, closeClient, err := connect(ctx, db, project, uid)
	check(t, err)
	defer closeClient()
	var p wire.Practice
	fixture(t, "contracts/practice.json", &p)
	for n := range 20 {
		p = practiceWithID(p, fmt.Sprintf("large-%d", n))
		p.Lines[1].Text = fmt.Sprintf("%d %s", n, strings.Repeat("길", 76000))
		check(t, publication.Save(ctx, db, p))
	}
	_, err = db.Exec("UPDATE outbox SET acked_at=1")
	check(t, err)
	request := r.user.Collection("restores").Doc(strings.Repeat("a", 32))
	_, err = request.Create(ctx, map[string]any{"version": 1, "status": "requested", "requestedAt": firestore.ServerTimestamp})
	check(t, err)
	stale, err := request.Get(ctx)
	check(t, err)
	_, err = request.Collection("parts").Doc("0").Create(ctx, map[string]any{"data": []byte("old")})
	check(t, err)
	var e wire.Event
	fixture(t, "contracts/generation.json", &e)
	post := func(event wire.Event) {
		t.Helper()
		data, err := json.Marshal(event)
		check(t, err)
		_, err = r.user.Collection("events").Doc(event.ID).Create(ctx, envelope{Version: wire.Version, Payload: string(data)})
		check(t, err)
	}
	post(e)
	legacyID := e.ID
	e.ID, e.Stream, e.Sequence = "second", new(strings.Repeat("b", 32)), new(int64(2))
	post(e)
	if err := Sync(ctx, db, project, uid); !errors.Is(err, delivery.ErrIncompleteRestore) {
		t.Fatal("unexpected gap result", err)
	}
	blocked, err := request.Get(ctx)
	check(t, err)
	if blocked.Data()["status"] != "requested" || blocked.Data()["issue"] != "incomplete" {
		t.Fatal("not reporting incomplete history", blocked.Data())
	}
	e.ID, e.Sequence = "first", new(int64(1))
	post(e)
	check(t, Sync(ctx, db, project, uid))
	doc, err := request.Get(ctx)
	check(t, err)
	fields := doc.Data()
	if fields["status"] != "ready" || fields["count"].(int64) <= partsPerCommit || fields["issue"] != nil {
		t.Fatal(fields)
	}
	var body bytes.Buffer
	for n := range fields["count"].(int64) {
		part, err := request.Collection("parts").Doc(strconv.FormatInt(n, 10)).Get(ctx)
		check(t, err)
		body.Write(part.Data()["data"].([]byte))
	}
	var want bytes.Buffer
	check(t, delivery.Restore(ctx, db, func(data []byte) error { _, err := want.Write(data); return err }))
	if !bytes.Equal(body.Bytes(), want.Bytes()) || fields["sha256"] != fmt.Sprintf("%x", sha256.Sum256(want.Bytes())) {
		t.Fatal("mismatched snapshot")
	}
	if !bytes.Contains(body.Bytes(), []byte(legacyID)) {
		t.Fatal("legacy event missing")
	}
	_, err = request.Update(ctx, []firestore.Update{{Path: "status", Value: "done"}})
	check(t, err)
	if err = r.publishRestore(ctx, stale); err == nil {
		t.Fatal("stale uploader replaced a completed restore")
	}
	check(t, Sync(ctx, db, project, uid))
	if _, err = request.Get(ctx); status.Code(err) != codes.NotFound {
		t.Fatal("terminal marker not cleaned", err)
	}
	parts, err := request.Collection("parts").Documents(ctx).GetAll()
	check(t, err)
	if len(parts) != 0 {
		t.Fatal("orphaned data")
	}
}

func testLiveRestore(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	db := testDB(t)
	uid := fmt.Sprintf("restore-live-%d", time.Now().UnixNano())
	r, closeClient, err := connect(ctx, db, project, uid)
	check(t, err)
	defer closeClient()
	service, stop := context.WithCancel(ctx)
	stopped := make(chan error, 1)
	go func() { stopped <- Run(service, db, project, uid) }()
	defer func() {
		stop()
		select {
		case err := <-stopped:
			if !errors.Is(err, context.Canceled) {
				t.Errorf("service shutdown: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("restore listener did not stop")
		}
	}()
	request := r.user.Collection("restores").Doc(strings.Repeat("e", 32))
	// A visibly expired marker fences off old parts. This also verifies
	// that subsequent requests arrive via a live stream, not just startup.
	_, err = request.Create(ctx, map[string]any{
		"version": 1, "status": "ready", "requestedAt": time.Now().Add(-2 * restoreTTL),
	})
	check(t, err)
	wait := func(ref *firestore.DocumentRef, state string) map[string]any {
		t.Helper()
		for {
			doc, err := ref.Get(ctx)
			if state == "" && status.Code(err) == codes.NotFound {
				return nil
			}
			check(t, err)
			if doc.Data()["status"] == state {
				return doc.Data()
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	wait(request, "expired")
	broken := r.user.Collection("events").Doc("malformed")
	_, err = broken.Create(ctx, envelope{Version: wire.Version, Payload: "{}"})
	check(t, err)
	fresh := r.user.Collection("restores").Doc(strings.Repeat("c", 32))
	_, err = fresh.Create(ctx, map[string]any{"version": 1, "status": "requested", "requestedAt": firestore.ServerTimestamp})
	check(t, err)
	for {
		doc, err := fresh.Get(ctx)
		check(t, err)
		if doc.Data()["status"] != "requested" {
			t.Fatal("partial restore advertised")
		}
		if doc.Data()["issue"] == "incomplete" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	_, err = broken.Delete(ctx)
	check(t, err)
	ready := wait(fresh, "ready")
	if ready["issue"] != nil || ready["count"] != int64(0) || ready["sha256"] != fmt.Sprintf("%x", sha256.Sum256(nil)) {
		t.Fatal(ready)
	}
	_, err = fresh.Update(ctx, []firestore.Update{{Path: "status", Value: "cancelled"}})
	check(t, err)
	wait(fresh, "")
}
