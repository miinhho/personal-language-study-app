package database

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

const backupName = "study-auto-2006-01-02.sqlite"

// RunBackups captures the first opportunity on each local day. Recheck the
// wall clock after sleep or a time change rather than waiting a full 24 hours.
func RunBackups(ctx context.Context, dbPath string) {
	var completed string
	for ctx.Err() == nil {
		name := time.Now().Format(backupName)
		if name != completed {
			if err := dailyBackup(ctx, dbPath, name); err == nil {
				completed = name
				slog.Info("daily backup ready", "snapshot", name)
			} else if ctx.Err() == nil {
				// SQLite errors can include private paths and database contents.
				slog.Warn("daily backup or retention failed. Check space, permissions and snapshot destination", "snapshot", name, "retry", "5m")
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Minute):
		}
	}
}

func dailyBackup(ctx context.Context, dbPath, today string) error {
	dir, err := filepath.Abs(dbPath + ".backups")
	if err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("expected a dedicated backup directory")
	}
	dst := filepath.Join(dir, today)
	if file, err := os.Lstat(dst); errors.Is(err, os.ErrNotExist) {
		if err := Backup(ctx, dbPath, dst); err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else if !file.Mode().IsRegular() || !isSnapshot(ctx, dst) {
		return errors.New("today's backup destination is occupied")
	}

	// ReadDir returns filenames in order. Ignore dates ahead of the local
	// clock so rolling it back cannot evict today's backup or its predecessors.
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	const keep = 7
	var older []string
	for _, entry := range entries {
		name := entry.Name()
		if name < today && entry.Type().IsRegular() {
			if _, err := time.Parse(backupName, name); err == nil {
				older = append(older, filepath.Join(dir, name))
			}
		}
	}
	if len(older) < keep {
		return ctx.Err()
	}

	// Only pay for integrity checks when a file could be removed. Neither a
	// damaged backup nor a live DB may displace a restorable snapshot.
	kept := 1 // Today's validated snapshot.
	for i := len(older) - 1; i >= 0; i-- {
		path := older[i]
		if !isSnapshot(ctx, path) {
			continue
		}
		if kept < keep {
			kept++
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// Exclude live databases, unrelated files and invalid snapshots, including
// during a restart after publication but before pruning.
func isSnapshot(ctx context.Context, path string) bool {
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Lstat(path + suffix); !errors.Is(err, os.ErrNotExist) {
			return false
		}
	}
	db, err := connect(path, "mode=ro&immutable=1")
	if err != nil {
		return false
	}
	defer db.Close()
	return studySchema(ctx, db) == nil && checkSnapshot(ctx, db) == nil
}
