package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/acp"
	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/generator"
	"github.com/miinhho/personal-language-study-app/backend/internal/relay"
	"github.com/miinhho/personal-language-study-app/backend/internal/studytools"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:])
	stop()
	if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, flag.ErrHelp) {
		slog.Error("study service", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	dir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	tools := len(args) > 0 && args[0] == "tools"
	if tools {
		args = args[1:]
	}
	flags := flag.NewFlagSet("server", flag.ContinueOnError)
	path := flags.String("db", filepath.Join(dir, "language-study", "study.sqlite"), "local SQLite file")
	lexicon := flags.String("lexicon", "../pipeline/data/lexicon.sqlite", "read-only dictionary")
	check := flags.Bool("check", false, "verify database initialization and report unread stock")
	qualityStats := flags.Bool("quality-stats", false, "report generation quality statistics for -lang from the local database")
	backup := flags.String("backup", "", "write a consistent SQLite snapshot to a new file")
	restore := flags.String("restore", "", "restore a snapshot into a new, explicitly named -db file")
	project := flags.String("project", "demo-study", "Firestore project")
	owner := flags.String("owner", "", "owner UID (defaults to study-owner only for demo projects)")
	sync := flags.Bool("sync", false, "reconcile Firestore once")
	serve := flags.Bool("serve", false, "listen for events and retry outgoing deliveries")
	lang := flags.String("lang", "en", "en or ja for lookup or generation")
	lemma := flags.String("lookup", "", "search the dictionary for a lemma")
	related := flags.String("related", "", "list related expressions by sense ID")
	cue := flags.String("cue", "", "rank -lookup results by a same-language context word or sense ID")
	offset := flags.Int("offset", 0, "skip results for -lookup or -related (50 per page)")
	file := flags.String("import", "", "validate and store a practice JSON file")
	daily := flags.Bool("daily", false, "publish today's planned lessons or fail if incomplete. Follow with -- and an ACP command")
	maintain := flags.Bool("maintain", false, "check today's lesson plan periodically. Follow with -- and an ACP command")
	dailyCalls := flags.Int("daily-calls", 0, "override the per-language daily ACP ceiling for this invocation only (2-200, default 12 per planned publication, minimum 40). Calls already spent today still count. Only usage is persisted")
	if err := flags.Parse(args); err != nil {
		return err
	}
	actions := 0
	for _, selected := range []bool{tools, *check, *qualityStats, *backup != "", *restore != "", *serve, *sync, *lemma != "", *related != "", *file != "", *daily, *maintain} {
		if selected {
			actions++
		}
	}
	if actions != 1 || *path == "" || (*lang != "en" && *lang != "ja") ||
		((*daily || *maintain) && flags.NArg() == 0) || (flags.NArg() > 0 && !*daily && !*maintain && *file == "") {
		flags.Usage()
		return errors.New("select exactly one operation, with an adapter command only for -daily, -maintain or -import")
	}
	if *cue != "" && *lemma == "" {
		return errors.New("-cue requires -lookup")
	}
	var explicitBudget bool
	flags.Visit(func(f *flag.Flag) { explicitBudget = explicitBudget || f.Name == "daily-calls" })
	if explicitBudget && ((!*daily && !*maintain) || *dailyCalls < 2 || *dailyCalls > 200) {
		return errors.New("-daily-calls requires -daily or -maintain and a value from 2 to 200")
	}
	if *offset < 0 || (*offset > 0 && *lemma == "" && *related == "") {
		return errors.New("-offset must be nonnegative and used with -lookup or -related")
	}
	if (*sync || *serve) && strings.TrimSpace(*owner) == "" {
		if !strings.HasPrefix(*project, "demo-") {
			return errors.New("specify -owner for non-demo projects")
		}
		*owner = "study-owner"
	}
	if *backup != "" {
		return database.Backup(ctx, *path, *backup)
	}
	if *restore != "" {
		var explicit bool
		flags.Visit(func(f *flag.Flag) { explicit = explicit || f.Name == "db" })
		if !explicit {
			return errors.New("specify a new -db file for restore")
		}
		return database.Restore(ctx, *restore, *path)
	}
	var lex *sql.DB
	if tools || *lemma != "" || *related != "" || *file != "" {
		lex, err = database.OpenLexicon(ctx, *lexicon)
		if err != nil {
			return err
		}
		defer lex.Close()
		if tools {
			return studytools.ServeTools(ctx, lex)
		}
		if *lemma != "" || *related != "" {
			senses, err := studytools.Search(ctx, lex, studytools.Lookup{
				Lang: *lang, Lemma: *lemma, RelatedTo: *related, Cue: *cue, Offset: *offset,
			})
			if err != nil {
				return err
			}
			return json.NewEncoder(os.Stdout).Encode(senses)
		}
	}
	db, err := database.Open(ctx, *path)
	if err != nil {
		return err
	}
	defer db.Close()
	switch {
	case *daily || *maintain:
		generate := func(ctx context.Context, prompt string) (string, error) {
			return acp.Generate(ctx, flags.Args(), prompt, *lexicon)
		}
		if *maintain {
			return maintainStock(ctx, db, *lexicon, *lang, *dailyCalls, generate)
		}
		source := maintenanceSource(db, *lang, *dailyCalls, generate, nil)
		day, err := runDaily(ctx, db, *lexicon, *lang, source)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return errors.New("daily publication interrupted")
			}
			return err
		}
		status, err := dailyStatus(ctx, db, *lang, day)
		if err != nil {
			return err
		}
		fmt.Println(status)
		return nil
	case *serve:
		return relay.Run(ctx, db, *project, *owner)
	case *sync:
		return relay.Sync(ctx, db, *project, *owner)
	case *file != "":
		src, err := os.Open(*file)
		if err != nil {
			return err
		}
		defer src.Close()
		var review generator.Generate
		if flags.NArg() > 0 {
			review = func(ctx context.Context, prompt string) (string, error) {
				return acp.Generate(ctx, flags.Args(), prompt, *lexicon)
			}
		}
		return importPractice(ctx, db, lex, src, review)
	case *qualityStats:
		stats, err := database.StageStats(ctx, db, *lang)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(stats)
	case *check:
		day := time.Now().Format(time.DateOnly)
		for _, language := range []string{"en", "ja"} {
			status, err := dailyStatus(ctx, db, language, day)
			if err != nil {
				return err
			}
			fmt.Println(status)
		}
	}
	return nil
}

func dailyStatus(ctx context.Context, db *sql.DB, lang, day string) (string, error) {
	n, err := database.Unread(ctx, db, lang)
	if err != nil {
		return "", err
	}
	plan, err := database.DailyPlan(ctx, db, lang, day)
	if err != nil {
		return "", err
	}
	if plan == nil {
		return fmt.Sprintf("%s unread: %d\n%s daily for %s: not started", lang, n, day, lang), nil
	}
	progress, err := dailyProgress(ctx, db, lang, plan)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s unread: %d\n%s", lang, n, progress), nil
}

// An adapter is optional for manual imports. When provided, its independent
// review must succeed before the practice or its outbox entry can be saved.
func importPractice(ctx context.Context, db, lex *sql.DB, src io.Reader, review generator.Generate) error {
	p, err := generator.Parse(ctx, lex, src, "")
	if err != nil {
		return err
	}
	if review != nil {
		if err := generator.ReviewImport(ctx, db, lex, p, review); err != nil {
			return err
		}
	}
	if err := database.Save(ctx, db, p); err != nil {
		return err
	}
	slog.Info("practice queued", "id", p.ID)
	return nil
}
