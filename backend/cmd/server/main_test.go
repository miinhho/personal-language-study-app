package main

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/importer"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestImportReviewBeforeSave(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	lexPath := filepath.Join(dir, "lex.sqlite")
	lex, err := sql.Open("sqlite3", lexPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lex.Exec(`CREATE TABLE senses(id,lang,lemma,gloss,reading); CREATE TABLE forms(lemma,sense);
        INSERT INTO senses VALUES('en:arrive','en','make it','arrive in time','');`); err != nil {
		t.Fatal(err)
	}
	if err := lex.Close(); err != nil {
		t.Fatal(err)
	}
	lex, err = database.OpenLexicon(ctx, lexPath)
	if err != nil {
		t.Fatal(err)
	}
	defer lex.Close()
	data, err := os.ReadFile("../../../contracts/practice.json")
	if err != nil {
		t.Fatal(err)
	}
	const approved = `{"listeners":[["A"],["B"]],"quotedAudience":[],"categoryConflict":"","participants":["B","A"],"literal":"Meeting","setup":"","dialogue":"","cards":[],"replace":false}`
	for _, tc := range []struct {
		name, report, transcript  string
		failure, manual, wantSave bool
	}{
		{"manual", "", "", false, true, true},
		{"approved", approved, coherent, false, false, true},
		{"coherence gap", approved, incoherent, false, false, false},
		{"malformed coherence", approved, `{"gap":""}`, false, false, false},
		{"coherence unavailable", approved, "", true, false, false},
		{"revise", `{"listeners":[["A"],["B"]],"quotedAudience":[],"categoryConflict":"","participants":["B","A"],"literal":"Meeting","setup":"","dialogue":"번역을 확인하세요.","cards":[],"replace":false}`, "", false, false, false},
		{"rejected", `{"listeners":[["A"],["B"]],"quotedAudience":[],"categoryConflict":"","participants":["B","A"],"literal":"Meeting","setup":"","dialogue":"상황이 맞지 않습니다.","cards":[],"replace":true}`, "", false, false, false},
		{"malformed", `{"decision":"approve"}`, "", false, false, false},
		{"adapter failed", "", "", true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			calls := 0
			var review func(context.Context, string) (string, error)
			if !tc.manual {
				review = func(_ context.Context, prompt string) (string, error) {
					calls++
					if calls == 2 {
						if !strings.HasPrefix(prompt, coherencePrefix) || !strings.Contains(prompt, "B: 🚆 Can we make it?\nA: If we hurry.") || strings.Contains(prompt, "arrive in time") {
							t.Fatal("expected independent transcript without dictionary evidence")
						}
						if tc.failure {
							return "", errors.New("coherence unavailable")
						}
						return tc.transcript, nil
					}
					if !strings.HasPrefix(prompt, "Review one") || !strings.Contains(prompt, "arrive in time") {
						t.Fatal("review missing dialogue or dictionary evidence")
					}
					if tc.failure && tc.report == "" {
						return "", errors.New("adapter failed")
					}
					return tc.report, nil
				}
			}
			err = importer.Import(ctx, db, lex, strings.NewReader(string(data)), review)
			if (err == nil) != tc.wantSave {
				t.Fatalf("unexpected result: %v", err)
			}
			wantCalls := 1
			if tc.manual {
				wantCalls = 0
			} else if tc.report == approved {
				wantCalls = 2
			}
			if calls != wantCalls {
				t.Fatalf("review calls=%d want=%d", calls, wantCalls)
			}
			for _, table := range []string{"practices", "outbox"} {
				var n int
				if err := db.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
					t.Fatal(err)
				}
				want := 0
				if tc.wantSave {
					want = 1
				}
				if n != want {
					t.Fatalf("%s got %d want %d", table, n, want)
				}
			}
		})
	}
	if err := run(ctx, []string{"-db", filepath.Join(dir, "cli.sqlite"), "-lexicon", lexPath, "-import", "../../../contracts/practice.json"}); err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, []string{"-check", "--", "adapter"}); err == nil {
		t.Fatal("accepted adapter for unrelated operation")
	}
}

func TestMissingBackupSource(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "missing.sqlite")
	dst := filepath.Join(dir, "backup.sqlite")
	if err := run(t.Context(), []string{"-db", src, "-backup", dst}); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing source: %v", err)
	}
	for _, path := range []string{src, dst} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unexpected backup artifact %q: %v", path, err)
		}
	}
}

func TestQualityStatsReportsOnlySelectedLanguageCounts(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	path := filepath.Join(dir, "study.sqlite")
	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct{ lang, payload string }{
		{"en", `[{"accepted":true,"reason":"private learner content"},{"accepted":false}]`},
		{"ja", `{"accepted":true}`},
	} {
		if err := publication.RecordStage(ctx, db, row.lang, "run", "review", row.payload); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	output, err := os.Create(filepath.Join(dir, "stats.json"))
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = output
	err = run(ctx, []string{"-db", path, "-quality-stats", "-lang", "en"})
	os.Stdout = stdout
	if closeErr := output.Close(); err != nil || closeErr != nil {
		t.Fatalf("quality stats: %v, close: %v", err, closeErr)
	}
	data, err := os.ReadFile(output.Name())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "private") {
		t.Fatal("quality stats exposed learner content")
	}
	var stats []publication.StageStat
	if err := json.Unmarshal(data, &stats); err != nil || len(stats) != 1 || stats[0] != (publication.StageStat{Stage: "review", Outputs: 1, ValidJSON: 1, Accepted: 1, Rejected: 1}) {
		t.Fatalf("unexpected stats %s: %v", data, err)
	}
	if err := run(ctx, []string{"-db", path, "-quality-stats", "-check"}); err == nil {
		t.Fatal("accepted multiple operations")
	}
}

func TestOwnerRequiredOutsideEmulator(t *testing.T) {
	t.Setenv("FIRESTORE_EMULATOR_HOST", "127.0.0.1:8080")
	path := filepath.Join(t.TempDir(), "study.sqlite")
	for _, action := range []string{"-sync", "-serve"} {
		err := run(t.Context(), []string{"-db", path, "-project", "example", action})
		if err == nil || !strings.Contains(err.Error(), "-owner") {
			t.Fatalf("%s without owner: %v", action, err)
		}
	}
}

func TestSnapshot(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	src := filepath.Join(dir, "study.sqlite")
	dst := filepath.Join(dir, "백업 #1.sqlite")
	db, err := database.Open(ctx, src)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	data, err := os.ReadFile("../../../contracts/practice-ja.json")
	if err != nil {
		t.Fatal(err)
	}
	var practice wire.Practice
	if err := json.Unmarshal(data, &practice); err != nil {
		t.Fatal(err)
	}
	if err := publication.Save(ctx, db, practice); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO refill_leases VALUES ('ja','old-worker',9999999999999)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO events VALUES ('id','{}',101)"); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(src + "-wal"); err != nil || info.Size() == 0 {
		t.Fatal("expected committed WAL data")
	}
	if err := run(ctx, []string{"-db", src, "-backup", dst}); err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, []string{"-db", src, "-backup", dst}); err == nil {
		t.Fatal("overwrote existing snapshot")
	}
	if _, err := db.Exec("UPDATE events SET received_at=102"); err != nil {
		t.Fatal(err)
	}
	recovered := filepath.Join(dir, "복원 #1.sqlite")
	if err := run(ctx, []string{"-db", recovered, "-restore", dst}); err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, []string{"-db", src, "-restore", dst}); err == nil {
		t.Fatal("overwrote live source")
	}
	copyDB, err := database.Open(ctx, recovered)
	if err != nil {
		t.Fatal(err)
	}
	defer copyDB.Close()
	snapshot, err := database.Open(ctx, dst)
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Close()
	for _, check := range []struct {
		db            *sql.DB
		stamp, leases int
	}{{db, 102, 1}, {snapshot, 101, 1}, {copyDB, 101, 0}} {
		var stamp, leases int
		var id string
		err := check.db.QueryRow(`SELECT received_at, (SELECT count(*) FROM refill_leases),
            (SELECT id FROM outbox WHERE acked_at IS NULL) FROM events WHERE id='id'`).Scan(&stamp, &leases, &id)
		if err != nil || stamp != check.stamp || leases != check.leases || id != practice.ID {
			t.Fatalf("unexpected event, lease or outbox: %d %d %q %v", stamp, leases, id, err)
		}
	}
}

func TestSnapshotRejectsInvalidSource(t *testing.T) {
	for _, kind := range []string{"garbage", "foreign", "future", "orphan", "incomplete", "attempts", "leases", "history", "chunks", "binding", "recovery"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(t.TempDir(), "source.sqlite")
			dst := filepath.Join(dir, "copy.sqlite")
			if kind == "garbage" {
				if err := os.WriteFile(src, []byte("corrupt"), 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				var db *sql.DB
				var err error
				if kind == "foreign" {
					db, err = sql.Open("sqlite3", src)
				} else {
					db, err = database.Open(t.Context(), src)
				}
				if err != nil {
					t.Fatal(err)
				}
				query := map[string]string{
					"foreign":    "CREATE TABLE senses(id TEXT PRIMARY KEY)",
					"future":     "UPDATE goose_db_version SET version_id=999 WHERE version_id=(SELECT max(version_id) FROM goose_db_version)",
					"orphan":     "PRAGMA foreign_keys=OFF; INSERT INTO tags VALUES ('missing','travel')",
					"incomplete": "DROP TABLE outbox",
					"attempts":   "ALTER TABLE outbox DROP COLUMN attempts",
					"leases":     "DROP TABLE refill_leases",
					"history":    "DROP TABLE generation_history",
					"chunks":     "DROP TABLE chunks",
					"binding":    "DROP TABLE relay_binding",
					"recovery":   "DROP TABLE generation_recovery",
				}
				if _, err := db.Exec(query[kind]); err != nil {
					t.Fatal(err)
				}
				if err := db.Close(); err != nil {
					t.Fatal(err)
				}
			}
			for _, args := range [][]string{{"-restore", src, "-db", dst}, {"-db", src, "-backup", dst}} {
				if err := run(t.Context(), args); err == nil {
					t.Fatalf("accepted %s", kind)
				}
				if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
					t.Fatalf("unexpected output: %v %v", entries, err)
				}
			}
		})
	}
}

func TestRestoreRequiresFreshDestination(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "source.sqlite")
	dst := filepath.Join(dir, "copy.sqlite")
	db, err := database.Open(t.Context(), src)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := run(t.Context(), []string{"-restore", src}); err == nil || !strings.Contains(err.Error(), "-db") {
		t.Fatalf("missing destination: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	args := []string{"-restore", src, "-db", dst}
	if err := run(ctx, args); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled restore: %v", err)
	}
	if err := os.WriteFile(dst+"-wal", []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run(t.Context(), args); err == nil {
		t.Fatal("restored over existing WAL")
	}
	if _, err := os.Stat(dst); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected destination: %v", err)
	}
}
