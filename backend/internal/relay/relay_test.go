package relay

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
	"google.golang.org/api/fcm/v1"
	"google.golang.org/api/option"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := database.Open(t.Context(), filepath.Join(t.TempDir(), "pc.sqlite"))
	check(t, err)
	t.Cleanup(func() { db.Close() })
	return db
}

func TestAmbiguousOutboxRemainsPending(t *testing.T) {
	ctx := t.Context()
	db := testDB(t)
	var p wire.Practice
	fixture(t, "contracts/practice.json", &p)
	check(t, publication.Save(ctx, db, p))
	payload, err := jsonv2.Marshal(p)
	check(t, err)
	bad := strings.Replace(string(payload), `"title":`, `"Title":"other","title":`, 1)
	_, err = db.Exec("UPDATE outbox SET payload=?", bad)
	check(t, err)
	r := relay{db: db}
	if err := r.send(ctx, false); err == nil {
		t.Fatal("accepted ambiguous practice")
	}
	now := time.Now()
	due, err := delivery.NextDuePractice(ctx, db, now)
	check(t, err)
	pending, err := delivery.NextPendingPractice(ctx, db, "")
	check(t, err)
	if due != nil || pending == nil || pending.Attempts != 1 || pending.Payload != bad {
		t.Fatal("failed attempt must back off and retain the original payload")
	}
}

func TestDemoRequiresLoopback(t *testing.T) {
	for _, address := range []string{"", "example.com:8080", "127.0.0.1", "192.0.2.1:8080"} {
		t.Setenv("FIRESTORE_EMULATOR_HOST", address)
		if _, _, err := connect(t.Context(), nil, "demo-study", "study-owner"); err == nil {
			t.Fatalf("accepted %q", address)
		}
	}
	t.Setenv("FIRESTORE_EMULATOR_HOST", "127.0.0.1:8080")
	if _, _, err := connect(t.Context(), nil, "other-project", "study-owner"); err == nil {
		t.Fatal("non-demo project accepted by emulator")
	}
}

func TestReadEnvelope(t *testing.T) {
	for _, fields := range []map[string]any{
		{"version": 1.0, "acked": false, "payload": "{}"},
		{"version": int64(2), "acked": true, "payload": "{}"},
		{"version": int64(1), "payload": "{}"},
		{"version": int64(1), "acked": false, "payload": 42},
		{"version": int64(1), "acked": false, "payload": "{}", "extra": true},
	} {
		if _, ok := readEnvelope(fields); ok {
			t.Errorf("accepted malformed envelope: %v", fields)
		}
	}
}

func TestWakeUpHint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/projects/test/messages:send" {
			t.Error(r.Method, r.URL.Path)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		raw, err := json.Marshal(body)
		if err != nil || string(raw) != `{"message":{"android":{"collapseKey":"sync"},"data":{"sync":"1"},"topic":"sync"}}` {
			t.Error("unexpected payload", string(raw), err)
		}
		_, _ = io.WriteString(w, "{}")
	}))
	defer server.Close()
	service, err := fcm.NewService(t.Context(), option.WithEndpoint(server.URL+"/"), option.WithoutAuthentication())
	check(t, err)
	check(t, sendHint(t.Context(), service, "test"))
}

func fixture(t *testing.T, path string, value any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("../../..", path))
	check(t, err)
	check(t, json.Unmarshal(raw, value))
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

// Use a real emulator-issued token for the client side of the exchange.
func mobile(t *testing.T, path string, fields map[string]any) envelope {
	t.Helper()
	method := "GET"
	var body io.Reader
	if fields != nil {
		method = "PATCH"
		b, err := json.Marshal(map[string]any{"fields": fields})
		check(t, err)
		body = bytes.NewReader(b)
	}
	const base = "http://127.0.0.1:8080/v1/projects/demo-study/databases/(default)/documents/users/study-owner/"
	req, err := http.NewRequestWithContext(t.Context(), method, base+path, body)
	check(t, err)
	req.Header.Set("Authorization", "Bearer "+os.Getenv("STUDY_TEST_TOKEN"))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	check(t, err)
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatal(method, path, resp.Status)
	}
	var result struct {
		Fields struct {
			Version struct {
				IntegerValue int `json:"integerValue,string"`
			}
			Payload struct{ StringValue string }
			Acked   struct{ BooleanValue bool }
		}
	}
	check(t, json.NewDecoder(resp.Body).Decode(&result))
	return envelope{result.Fields.Version.IntegerValue, result.Fields.Payload.StringValue, result.Fields.Acked.BooleanValue}
}

// A just-cancelled emulator listener can surface a server-side Canceled
// on the next admin write. Reconcile that ambiguous result before retrying
// an idempotent fixture assignment. Never retry a cancelled caller or a
// production operation here.
func setFixtureField(t *testing.T, ctx context.Context, ref *firestore.DocumentRef, field string, value any) {
	t.Helper()
	update := []firestore.Update{{Path: field, Value: value}}
	_, err := ref.Update(ctx, update)
	if status.Code(err) == codes.Canceled && ctx.Err() == nil {
		doc, readErr := ref.Get(ctx)
		check(t, readErr)
		current, readErr := doc.DataAt(field)
		check(t, readErr)
		if current == value {
			return
		}
		_, err = ref.Update(ctx, update)
	}
	check(t, err)
}

func TestEmulator(t *testing.T) {
	if os.Getenv("STUDY_TEST_TOKEN") == "" {
		t.Skip("run npm test in firebase/ to launch isolated emulators")
	}
	if os.Getenv("FIRESTORE_EMULATOR_HOST") != "127.0.0.1:8080" {
		t.Fatal("local emulator required")
	}
	const project, uid = "demo-study", "study-owner"
	t.Setenv("STUDY_FCM", "1")
	db := testDB(t)
	ctx := t.Context()
	var p wire.Practice
	var events []json.RawMessage
	if os.Getenv("STUDY_GENERATED") == "1" {
		fixture(t, "data/generated-practice.json", &p)
		fixture(t, "data/generated-events.json", &events)
	} else {
		fixture(t, "contracts/practice.json", &p)
		events = make([]json.RawMessage, 2)
		fixture(t, "contracts/event.json", &events[0])
		fixture(t, "contracts/generation.json", &events[1])
	}
	if len(events) == 0 {
		t.Fatal("no events")
	}
	check(t, publication.Save(ctx, db, p))
	t.Run("disconnected", func(t *testing.T) {
		t.Setenv("FIRESTORE_EMULATOR_HOST", "127.0.0.1:0")
		offline, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		defer cancel()
		if Sync(offline, db, project, uid) == nil {
			t.Fatal("disconnected sync succeeded")
		}
		var pending int
		check(t, db.QueryRow("SELECT count(*) FROM outbox WHERE acked_at IS NULL").Scan(&pending))
		if pending != 1 {
			t.Fatal("lost pending practice")
		}
	})
	check(t, Sync(ctx, db, project, uid))
	published := mobile(t, "practices/"+p.ID, nil)
	expected, err := jsonv2.Marshal(p)
	check(t, err)
	if published != (envelope{wire.Version, string(expected), false}) {
		t.Fatal("practice mismatch")
	}
	r, closeClient, err := connect(ctx, db, project, uid)
	check(t, err)
	defer closeClient()
	if r.notifyProject != "" {
		t.Fatal("enabled FCM for emulator")
	}
	// A second automatic pass respects the persisted next_attempt.
	check(t, r.send(ctx, false))
	var attempts int
	check(t, db.QueryRow("SELECT attempts FROM outbox").Scan(&attempts))
	if attempts != 1 {
		t.Fatal("ignored backoff")
	}
	mobile(t, "practices/"+p.ID+"?updateMask.fieldPaths=acked", map[string]any{"acked": map[string]bool{"booleanValue": true}})
	check(t, r.prune(ctx, time.Now().Add(time.Hour)))
	if !mobile(t, "practices/"+p.ID, nil).Acked {
		t.Fatal("deleted ACK before PC reconciliation")
	}
	check(t, Sync(ctx, db, project, uid))
	var acknowledged int64
	check(t, db.QueryRow("SELECT acked_at FROM outbox").Scan(&acknowledged))
	if acknowledged <= 0 {
		t.Fatal("outbox was not acknowledged")
	}

	// Exercise the live subscription, then replay after simulating a lost ACK.
	listen, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Run(listen, db, project, uid) }()
	var first string
	for _, payload := range events {
		var e wire.Event
		check(t, json.Unmarshal(payload, &e))
		check(t, e.Validate())
		if first == "" {
			first = e.ID
		}
		mobile(t, "events/"+e.ID, map[string]any{
			"version": map[string]string{"integerValue": "1"},
			"payload": map[string]string{"stringValue": string(payload)},
			"acked":   map[string]bool{"booleanValue": false},
		})
		until := time.Now().Add(10 * time.Second)
		for !mobile(t, "events/"+e.ID, nil).Acked {
			if time.Now().After(until) {
				t.Fatal("subscription failed to ACK event", e.ID)
			}
			time.Sleep(50 * time.Millisecond)
		}
		var stored string
		check(t, db.QueryRow("SELECT payload FROM events WHERE id=?", e.ID).Scan(&stored))
		if stored != string(payload) {
			t.Fatal("acknowledged different event")
		}
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	ref := r.user.Collection("events").Doc(first)
	setFixtureField(t, ctx, ref, "acked", false)
	if mobile(t, "events/"+first, nil).Acked {
		t.Fatal("lost-ACK fixture was not applied")
	}
	check(t, Sync(ctx, db, project, uid))
	var count int
	check(t, db.QueryRow("SELECT count(*) FROM events").Scan(&count))
	if count != len(events) || !mobile(t, "events/"+first, nil).Acked {
		t.Fatal("replay mismatch")
	}
	if n, err := learner.Unread(ctx, db, p.Lang); err != nil || n != 0 {
		t.Fatalf("unread=%d err=%v", n, err)
	}
	bad := r.user.Collection("events").Doc("wrong-id")
	_, err = bad.Create(ctx, envelope{wire.Version, string(events[0]), false})
	check(t, err)
	if Sync(ctx, db, project, uid) == nil || mobile(t, "events/wrong-id", nil).Acked {
		t.Fatal("acknowledged invalid event")
	}
	// The invalid document remains pending. It must not close the stream
	// before another event can be delivered.
	t.Run("keep listening after rejected event", func(t *testing.T) {
		stream, stop := context.WithTimeout(ctx, 10*time.Second)
		defer stop()
		result := make(chan error, 1)
		go func() { result <- r.listen(stream) }()
		_, err := ref.Update(stream, []firestore.Update{{Path: "acked", Value: false}})
		check(t, err)
		for !mobile(t, "events/"+first, nil).Acked {
			select {
			case err := <-result:
				t.Fatal("listener stopped", err)
			case <-time.After(50 * time.Millisecond):
			}
		}
		stop()
		if err := <-result; !errors.Is(err, context.Canceled) && status.Code(err) != codes.Canceled {
			t.Fatal("unexpected listener termination", err)
		}
	})
	setFixtureField(t, ctx, ref, "version", int64(2))
	check(t, r.prune(ctx, time.Now().Add(time.Hour)))
	if _, err := ref.Get(ctx); err != nil {
		t.Fatal("removed unrecognized version", err)
	}
	_, err = ref.Update(ctx, []firestore.Update{{Path: "version", Value: wire.Version}})
	check(t, err)
	check(t, r.prune(ctx, time.Now().Add(time.Hour)))
	for _, doc := range []*firestore.DocumentRef{ref, r.user.Collection("practices").Doc(p.ID)} {
		if _, err := doc.Get(ctx); status.Code(err) != codes.NotFound {
			t.Fatal("expired ACK still present", err)
		}
	}
	if _, err := bad.Get(ctx); err != nil {
		t.Fatal("deleted pending event", err)
	}
	t.Logf("verified practice %s and %d events", p.ID, count)
}
