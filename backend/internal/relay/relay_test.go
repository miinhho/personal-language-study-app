package relay

import (
	"database/sql"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
	"google.golang.org/api/fcm/v1"
	"google.golang.org/api/option"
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
	for _, acked := range []bool{false, true} {
		got, ok := readEnvelope(map[string]any{"version": int64(1), "acked": acked, "payload": "{}"}, wire.Version)
		if !ok || got != (envelope{Version: 1, Acked: acked, Payload: "{}"}) {
			t.Fatalf("valid envelope changed: %+v, accepted=%v", got, ok)
		}
	}
	for _, fields := range []map[string]any{
		{"version": 1.0, "acked": false, "payload": "{}"},
		{"version": int64(2), "acked": true, "payload": "{}"},
		{"version": int64(1), "payload": "{}"},
		{"version": int64(1), "acked": false, "payload": 42},
		{"version": int64(1), "acked": false, "payload": "{}", "extra": true},
	} {
		if _, ok := readEnvelope(fields, wire.Version); ok {
			t.Errorf("accepted malformed envelope: %v", fields)
		}
	}
}

func TestPracticeEnvelopeVersion(t *testing.T) {
	for file, version := range map[string]int{
		"practice.json":       1,
		"practice-ja.json":    1,
		"practice-ja-v2.json": 2,
	} {
		t.Run(file, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("../../../contracts", file))
			check(t, err)
			var p wire.Practice
			check(t, jsonv2.Unmarshal(raw, &p))
			msg, err := practiceEnvelope(p.ID, string(raw))
			check(t, err)
			if msg != (envelope{Version: version, Payload: string(raw)}) {
				t.Fatalf("wrong version or changed payload: %+v", msg)
			}
			fields := map[string]any{"version": int64(version), "acked": true, "payload": msg.Payload}
			if _, ok := readACK("practices", p.ID, fields); !ok {
				t.Fatal("rejected matching ACK")
			}
			for _, other := range []int{1, 2, 3} {
				if other == version {
					continue
				}
				fields["version"] = int64(other)
				if _, ok := readACK("practices", p.ID, fields); ok {
					t.Errorf("accepted v%d ACK for v%d payload", other, version)
				}
			}
		})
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
		_, _ = io.WriteString(w, `{"name":"projects/test/messages/123"}`)
	}))
	defer server.Close()
	service, err := fcm.NewService(t.Context(), option.WithEndpoint(server.URL+"/"), option.WithoutAuthentication())
	check(t, err)
	receipt, err := sendHint(t.Context(), service, "test")
	check(t, err)
	if receipt != "projects/test/messages/123" {
		t.Fatal("missing FCM receipt", receipt)
	}
}

func TestHintRequiresConfirmedAcceptance(t *testing.T) {
	for _, code := range []int{http.StatusOK, http.StatusForbidden} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(code)
			_, _ = io.WriteString(w, "{}")
		}))
		service, err := fcm.NewService(t.Context(), option.WithEndpoint(server.URL+"/"), option.WithoutAuthentication())
		check(t, err)
		receipt, err := sendHint(t.Context(), service, "test")
		server.Close()
		if err == nil || receipt != "" {
			t.Errorf("accepted HTTP %d without a receipt", code)
		}
	}
}

func TestHintRequiresOptedInProductionTarget(t *testing.T) {
	t.Setenv("STUDY_FCM", "0")
	t.Setenv("FIRESTORE_EMULATOR_HOST", "")
	if hintsEnabled("study-project") {
		t.Fatal("enabled with no opt-in")
	}
	t.Setenv("STUDY_FCM", "1")
	if !hintsEnabled("study-project") || hintsEnabled("demo-study") || hintsEnabled("") {
		t.Fatal("only an explicit production project may send hints")
	}
	t.Setenv("FIRESTORE_EMULATOR_HOST", "127.0.0.1:8080")
	if hintsEnabled("study-project") {
		t.Fatal("emulator settings allowed a live message")
	}
}

func fixture(t *testing.T, path string, value any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("../../..", path))
	check(t, err)
	check(t, json.Unmarshal(raw, value))
}
