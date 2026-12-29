package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/generator"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/relay"
)

func runService(ctx context.Context, db *sql.DB, path, project, owner, lexicon string, command []string) error {
	return relay.RunWithWorker(ctx, db, project, owner, func(ctx context.Context, refresh func() error) {
		if len(command) == 0 {
			database.RunBackups(ctx, path)
			return
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			database.RunBackups(ctx, path)
		}()
		source := maintenanceSource(0, lessonAdapter(command, lexicon).Generate, time.Now)
		stock := serviceStock{adapter: command}
		for ctx.Err() == nil {
			delay := stock.update(ctx, db, lexicon, source, refresh)
			select {
			case <-ctx.Done():
			case <-time.After(delay):
			}
		}
		<-done
	})
}

// Both languages share one adapter process at a time, but have independent
// publication limits and retry clocks. Completed plans never grow that day.
type serviceStock struct {
	adapter   []string
	day       string
	languages [2]struct {
		maintenanceSchedule
		retry time.Time
	}
}

func (s *serviceStock) pauseToday() {
	for i := range s.languages {
		s.languages[i].exhaustedDay = s.day
	}
}

func (s *serviceStock) ready() bool {
	if len(s.adapter) > 0 {
		if _, err := exec.LookPath(s.adapter[0]); err != nil {
			return false
		}
	}
	// The Windows launcher passes an absolute entry script to Node.
	required := []string{os.Getenv("CODEX_PATH")}
	if len(s.adapter) > 1 && filepath.IsAbs(s.adapter[1]) {
		required = append(required, s.adapter[1])
	}
	for _, path := range required {
		if path != "" {
			if file, err := os.Stat(path); err != nil || !file.Mode().IsRegular() {
				return false
			}
		}
	}
	return true
}

func (s *serviceStock) update(ctx context.Context, db *sql.DB, lexicon string, source generator.Publisher, refresh func() error) time.Duration {
	now := source.Now
	day := now().Format(time.DateOnly)
	if day != s.day {
		*s = serviceStock{adapter: s.adapter, day: day}
	}
	for i, lang := range []string{"en", "ja"} {
		task := &s.languages[i]
		if task.exhaustedDay == day || now().Before(task.retry) {
			continue
		}
		// Reconcile before each attempt. The preceding language may have
		// occupied the adapter for minutes or the PC may have slept.
		if err := refresh(); err != nil {
			if ctx.Err() == nil {
				slog.Warn("waiting for incoming events before generation", "error", err)
			}
			return time.Minute
		}
		if ctx.Err() != nil || now().Format(time.DateOnly) != day {
			return 0
		}
		// An app update can move the Store executable while the worker is
		// asleep. Never spend the day's retries on a known missing binary.
		if !s.ready() {
			slog.Warn("ACP unavailable - check Node, Codex and adapter paths and restart the service")
			s.pauseToday()
			break
		}
		err := runDailyForDay(ctx, db, lexicon, lang, source, day)
		at := now().Round(0) // wall time includes sleep on platforms whose monotonic clock stops
		if ctx.Err() != nil || at.Format(time.DateOnly) != day {
			return 0
		}
		if err == nil {
			task.exhaustedDay = day
			slog.Info("daily plan complete", "language", lang, "day", day)
			continue
		}
		if errors.Is(err, publication.ErrRestored) {
			// Recovery can only resume on a later date. Keep syncing settings.
			s.pauseToday()
			slog.Warn("generation paused after restore")
			break
		}
		task.retry = at.Add(task.after(day, err, at))
		slog.Warn("daily generation incomplete", "language", lang, "error", err, "deferredUntilTomorrow", task.exhaustedDay == day)
	}

	// A short local timer notices clock changes and resume without querying
	// Firestore or opening the dictionary on an already completed day.
	at := now().Round(0)
	if at.Format(time.DateOnly) != day {
		return 0
	}
	next := time.Date(at.Year(), at.Month(), at.Day()+1, 0, 0, 0, 0, at.Location())
	delay := min(maintenanceInterval, next.Sub(at))
	for _, task := range s.languages {
		if task.exhaustedDay != day {
			delay = min(delay, task.retry.Sub(at))
		}
	}
	return delay
}
