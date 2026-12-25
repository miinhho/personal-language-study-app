package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

func main() {
	dir, err := os.UserConfigDir()
	if err != nil {
		slog.Error("locate user directory", "error", err)
		os.Exit(1)
	}
	path := flag.String("db", filepath.Join(dir, "language-study", "study.sqlite"), "local SQLite file")
	check := flag.Bool("check", false, "verify database initialization and exit")
	flag.Parse()
	if *path == "" || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := database.Open(ctx, *path)
	if err != nil {
		slog.Error("open database", "error", err)
		os.Exit(1)
	}
	defer db.Close()
	slog.Info("database ready")
	if !*check {
		<-ctx.Done()
		slog.Info("stopping")
	}
}
