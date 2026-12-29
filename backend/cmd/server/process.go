package main

import (
	"context"
	"errors"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Byte zero is owned by the OS for the process lifetime. Byte one carries
// a stop request. Never unlink the file: another process may be waiting on it.
func lockDatabase(path string, exclusive bool) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	held, err := tryLock(lock, exclusive)
	if !held {
		lock.Close()
		if err == nil {
			err = errors.New("another study process is using this database")
		}
		return nil, err
	}
	return lock, nil
}

func startService(ctx context.Context, path string) (context.Context, func(), error) {
	base := strings.ToLower(filepath.Base(path))
	if strings.HasSuffix(strings.ToLower(filepath.Dir(path)), ".backups") ||
		(strings.HasSuffix(base, ".sqlite") && (strings.HasPrefix(base, "study-auto-") || strings.Contains(base, ".before-"))) {
		return nil, nil, errors.New("restore the backup into a new database before starting the service")
	}
	lock, err := lockDatabase(path, true)
	if err != nil {
		return nil, nil, err
	}
	if _, err = lock.WriteAt([]byte{0}, 1); err != nil {
		lock.Close()
		return nil, nil, err
	}
	previous := slog.Default()
	writer, flags := log.Writer(), log.Flags()
	slog.SetDefault(serviceLogger(path + ".log"))
	// Dependencies using log.Print do not supply structured, safe messages.
	log.SetOutput(writer)
	log.SetFlags(flags)
	slog.Info("starting study service")
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		timer := time.NewTicker(time.Second)
		defer timer.Stop()
		var stop [1]byte
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				if _, err := lock.ReadAt(stop[:], 1); err != nil || stop[0] != 0 {
					cancel()
					return
				}
			}
		}
	}()
	return ctx, func() {
		cancel()
		<-done
		slog.Info("study service stopped")
		slog.SetDefault(previous)
		log.SetOutput(writer)
		log.SetFlags(flags)
		lock.Close()
	}, nil
}

func stopService(ctx context.Context, path string) error {
	lock, err := os.OpenFile(path+".lock", os.O_RDWR, 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer lock.Close()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for {
		// A shared lock succeeds alongside manual commands. Only -run
		// owns an exclusive lock and listens for stop requests.
		if acquired, err := tryLock(lock, false); err != nil || acquired {
			return err
		}
		if _, err := lock.WriteAt([]byte{1}, 1); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}
