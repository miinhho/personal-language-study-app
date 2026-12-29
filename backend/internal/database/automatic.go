package database

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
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

	return retainSnapshots(ctx, dir, 7, func(name string) bool {
		_, err := time.Parse(backupName, name)
		return err == nil && name <= today
	})
}

// PruneUpdateBackups only manages the timestamped names reserved by the
// Windows updater. A manual -backup never triggers retention.
func PruneUpdateBackups(ctx context.Context, dbPath string) error {
	info, err := os.Lstat(dbPath)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return errors.New("expected an existing study database")
	}
	live, err := connect(dbPath, "mode=ro&_busy_timeout=5000")
	if err != nil {
		return err
	}
	defer live.Close()
	if err := studySchema(ctx, live); err != nil {
		return err
	}
	if err := checkSnapshot(ctx, live); err != nil {
		return err
	}
	prefix := filepath.Base(dbPath) + ".before-"
	now := time.Now()
	return retainSnapshots(ctx, filepath.Dir(dbPath), 2, func(name string) bool {
		stamp, ok := strings.CutPrefix(name, prefix)
		if !ok {
			return false
		}
		// The launcher separates milliseconds with a dash, Go uses a dot.
		const seconds = "20060102-150405"
		const layout = seconds + ".000.sqlite"
		if len(stamp) != len(layout) || stamp[len(seconds)] != '-' {
			return false
		}
		stamp = stamp[:len(seconds)] + "." + stamp[len(seconds)+1:]
		parsed, err := time.Parse(layout, stamp)
		return err == nil && parsed.Format(layout) == stamp && stamp <= now.Format(layout)
	})
}

// ReadDir sorts names. Count only verified snapshots, newest first. Future
// dates are left alone when the local clock moves backwards.
func retainSnapshots(ctx context.Context, dir string, keep int, managed func(string) bool) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var older []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && managed(entry.Name()) {
			older = append(older, filepath.Join(dir, entry.Name()))
		}
	}
	if len(older) <= keep {
		return ctx.Err()
	}
	kept := 0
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
