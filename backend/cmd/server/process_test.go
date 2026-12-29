package main

import (
	"context"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestServiceRejectsSnapshotEvenByRelativeName(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, path := range []string{"study-auto-2026-12-29.sqlite", "study.sqlite.before-20261229-100000-001.sqlite"} {
		if _, closeService, err := startService(t.Context(), path); err == nil {
			closeService()
			t.Fatalf("accepted snapshot %s as live database", path)
		}
	}
}

func TestServiceExcludesManualWritersAndStopsWithoutTouchingDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "study.sqlite")
	manual, err := lockDatabase(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, closeService, err := startService(t.Context(), path); err == nil {
		closeService()
		t.Fatal("service raced existing manual worker")
	}
	manual.Close()
	ctx, closeService, err := startService(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"-sync"}, {"-daily", "--", "unused"}, {"-maintain", "--", "unused"}, {"-serve"}} {
		err := run(t.Context(), append([]string{"-db", path}, args...))
		if err == nil || !strings.Contains(err.Error(), "another study process") {
			t.Errorf("manual command %v not blocked: %v", args, err)
		}
	}
	if _, closeSecond, err := startService(t.Context(), path); err == nil {
		closeSecond()
		t.Error("second service started")
	}
	log.Print("private sentinel")
	slog.Warn("test warning", "id", "private sentinel", "error", status.Error(codes.Unauthenticated, "private sentinel"))
	wait, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- run(wait, []string{"-stop", "-db", path}) }()
	select {
	case <-ctx.Done():
	case <-wait.Done():
		t.Error("stop did not cancel the worker")
	}
	closeService()
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	if err := stopService(wait, path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("created a study DB while stopping or blocked")
	}
	data, err := os.ReadFile(path + ".log")
	if err != nil || strings.Contains(string(data), "private sentinel") || !strings.Contains(string(data), "renew PC login") {
		t.Fatalf("unsafe or missing diagnostic %s: %v", data, err)
	}
	manual, err = lockDatabase(path, false)
	if err != nil {
		t.Fatal("lock not released", err)
	}
	manual.Close()
}

func TestServiceLogRetainsOnlyPreviousFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "study.log")
	for _, s := range []string{"a", "b", "c"} {
		if _, err := serviceLog(path).Write([]byte(strings.Repeat(s, logLimit))); err != nil {
			t.Fatal(err)
		}
	}
	for suffix, expected := range map[string]byte{"": 'c', ".1": 'b'} {
		data, err := os.ReadFile(path + suffix)
		if err != nil || len(data) != logLimit || data[0] != expected {
			t.Fatalf("rotating log %q: %v", suffix, err)
		}
	}
}
