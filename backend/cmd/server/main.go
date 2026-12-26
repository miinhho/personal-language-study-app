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

	"github.com/miinhho/personal-language-study-app/backend/internal/acp"
	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/generator"
	"github.com/miinhho/personal-language-study-app/backend/internal/relay"
	"github.com/miinhho/personal-language-study-app/backend/internal/studytools"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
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
	target := flags.Int("target", 0, "refill unread stock up to 1-50 items. Follow with -- and an ACP command")
	maintain := flags.Int("maintain", 0, "continuously maintain unread stock up to 1-50 items. Follow with -- and an ACP command")
	low := flags.Int("low", 5, "refill when unread stock is at or below this level with -maintain")
	dailyCalls := flags.Int("daily-calls", 40, "maximum ACP calls per UTC day and language with -maintain (5-200)")
	batch := flags.Int("batch", 1, "draft and review 1-5 dialogues per group with -target or -maintain")
	if err := flags.Parse(args); err != nil {
		return err
	}
	actions := 0
	for _, selected := range []bool{tools, *check, *qualityStats, *backup != "", *restore != "", *serve, *sync, *lemma != "", *related != "", *file != "", *target != 0, *maintain != 0} {
		if selected {
			actions++
		}
	}
	if actions != 1 || *path == "" || (*lang != "en" && *lang != "ja") || *target < 0 || *target > 50 || *maintain < 0 || *maintain > 50 ||
		((*target > 0 || *maintain > 0) && flags.NArg() == 0) || (flags.NArg() > 0 && *target == 0 && *maintain == 0 && *file == "") {
		flags.Usage()
		return errors.New("select exactly one operation, with an adapter command only for -target, -maintain or -import")
	}
	if *cue != "" && *lemma == "" {
		return errors.New("-cue requires -lookup")
	}
	if *batch < 1 || *batch > 5 || (*batch != 1 && *target == 0 && *maintain == 0) {
		return errors.New("-batch requires -target or -maintain and a value from 1 to 5")
	}
	var maintenanceOptions, explicitLow bool
	flags.Visit(func(f *flag.Flag) {
		maintenanceOptions = maintenanceOptions || f.Name == "low" || f.Name == "daily-calls"
		explicitLow = explicitLow || f.Name == "low"
	})
	if *maintain > 0 && !explicitLow {
		*low = min(*low, *maintain-1)
	}
	if (*maintain == 0 && maintenanceOptions) || (*maintain > 0 && (*low < 0 || *low >= *maintain || *dailyCalls < 5 || *dailyCalls > 200)) {
		return errors.New("-low and -daily-calls require -maintain, with 0 <= low < target and 5 <= daily-calls <= 200")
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
	if tools || *lemma != "" || *related != "" || *file != "" || *target != 0 {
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
	case *maintain > 0:
		return maintainStock(ctx, db, *lexicon, *lang, *maintain, *low, *batch, *dailyCalls,
			func(ctx context.Context, prompt string) (string, error) {
				return acp.Generate(ctx, flags.Args(), prompt, *lexicon)
			})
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
	case *target > 0:
		source := generator.StockSource{Planned: true, Request: func(ctx context.Context, prompt string) (string, error) {
			return acp.Generate(ctx, flags.Args(), prompt, *lexicon)
		}}
		return source.Refill(ctx, db, lex, *lang, *target, *batch)
	case *qualityStats:
		stats, err := database.StageStats(ctx, db, *lang)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(stats)
	case *check:
		for _, language := range []string{"en", "ja"} {
			n, err := database.Unread(ctx, db, language)
			if err != nil {
				return err
			}
			fmt.Printf("%s unread: %d\n", language, n)
		}
	}
	return nil
}

// An adapter is optional for manual imports. When provided, its independent
// review must succeed before the practice or its outbox entry can be saved.
func importPractice(ctx context.Context, db, lex *sql.DB, src io.Reader, review generator.Generate) error {
	p, err := generator.Parse(ctx, lex, src, "")
	if err != nil {
		return err
	}
	if review != nil {
		prompt, err := generator.ReviewPrompt(ctx, lex, []wire.Practice{p})
		if err != nil {
			return err
		}
		report, err := review(ctx, prompt)
		if err != nil {
			return fmt.Errorf("review import: %w", err)
		}
		reasons, err := generator.CheckReview(report, 1)
		if err != nil {
			return fmt.Errorf("review import: %w", err)
		}
		if reasons[0] != "" {
			return fmt.Errorf("review rejected import: %s", reasons[0])
		}
		prompt, err = generator.ReleasePrompt([]wire.Practice{p})
		if err != nil {
			return err
		}
		report, err = review(ctx, prompt)
		if err != nil {
			return fmt.Errorf("release review import: %w", err)
		}
		reasons, err = generator.CheckRelease(report, 1)
		if err != nil {
			return fmt.Errorf("release review import: %w", err)
		}
		if reasons[0] != "" {
			return fmt.Errorf("release review rejected import: %s", reasons[0])
		}
	}
	if err := database.Save(ctx, db, p); err != nil {
		return err
	}
	slog.Info("practice queued", "id", p.ID)
	return nil
}
