package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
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
	"github.com/miinhho/personal-language-study-app/backend/internal/generator/review"
	"github.com/miinhho/personal-language-study-app/backend/internal/importer"
	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
	"github.com/miinhho/personal-language-study-app/backend/internal/metrics"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/relay"
	"github.com/miinhho/personal-language-study-app/backend/internal/studytools"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	args := os.Args[1:]
	var err error
	if len(args) == 1 && args[0] == "-background" {
		args, err = backgroundArgs()
	}
	if err == nil {
		err = run(ctx, args)
	}
	stop()
	if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, flag.ErrHelp) {
		slog.Error("study service", "error", err)
		os.Exit(1)
	}
}

func modelAdapter(command []string, lexicon string) acp.Adapter {
	return acp.Adapter{Command: command, Lexicon: lexicon, Model: "gpt-6-luna"}
}

func lessonAdapter(command []string, lexicon string) generator.Generate {
	return func(ctx context.Context, prompt string) (string, error) {
		adapter := modelAdapter(command, lexicon)
		adapter.RequiredTool = "lookup"
		if input, ok := review.FromContext(ctx); ok {
			data, err := json.Marshal(input)
			if err != nil {
				return "", err
			}
			adapter.RequiredTool = "check_review"
			adapter.ReviewInput = data
		}
		return adapter.Generate(ctx, prompt)
	}
}

func run(ctx context.Context, args []string) (result error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	tools := len(args) > 0 && args[0] == "tools"
	if tools {
		args = args[1:]
	}
	flags := flag.NewFlagSet("server", flag.ContinueOnError)
	var reviewPath string
	if tools {
		flags.StringVar(&reviewPath, "review-input", "", "temporary draft for the read-only daily review tool")
	}
	path := flags.String("db", filepath.Join(dir, "language-study", "study.sqlite"), "local SQLite file")
	lexicon := flags.String("lexicon", "../pipeline/data/lexicon.sqlite", "read-only dictionary")
	check := flags.Bool("check", false, "report recovery status, generation settings, plans and unread stock")
	resume := flags.Bool("resume-generation", false, "confirm both device settings after restore for future plans; requires -db, -confirm-en and -confirm-ja")
	var en, ja confirmedSettings
	flags.Var(&en, "confirm-en", "English daily/unread limit shown on the device, e.g. 3/21")
	flags.Var(&ja, "confirm-ja", "Japanese daily/unread limit shown on the device, e.g. 0/15")
	learningStats := flags.Bool("learning-stats", false, "report synced collections and review ratings for -lang (read-only)")
	qualityStats := flags.Bool("quality-stats", false, "report generation quality statistics for -lang from the local database")
	pruneUpdates := flags.Bool("prune-update-backups", false, "retain two verified pre-update snapshots for an explicit -db")
	backup := flags.String("backup", "", "write a consistent SQLite snapshot to a new file")
	restore := flags.String("restore", "", "restore a snapshot into a new, explicitly named -db file")
	project := flags.String("project", "demo-study", "Firestore project")
	owner := flags.String("owner", "", "owner UID (defaults to study-owner only for demo projects)")
	sync := flags.Bool("sync", false, "reconcile Firestore once")
	hint := flags.Bool("send-hint", false, "send one real FCM sync hint to -project with STUDY_FCM=1")
	redeliver := flags.Bool("redeliver-unread", false, "requeue acknowledged unread practices once; stop the PC service first and specify -db, -project and -owner")
	recoverBatches := flags.Bool("recover-batches", false, "reconcile a restored PC backup with the current phone; stop the service first")
	replaceRecovery := flags.Bool("replace-recovery", false, "restart recovery from the first batch of the current phone")
	serve := flags.Bool("serve", false, "listen for events and retry outgoing deliveries")
	service := flags.Bool("run", false, "sync and back up an existing database. Add -- and an ACP command for daily English and Japanese lessons")
	stop := flags.Bool("stop", false, "request a graceful shutdown of the service for -db")
	lang := flags.String("lang", "en", "en or ja for lookup or generation")
	lemma := flags.String("lookup", "", "search the dictionary for a lemma")
	related := flags.String("related", "", "list related expressions by sense ID")
	cue := flags.String("cue", "", "rank -lookup results by a same-language context word or sense ID")
	offset := flags.Int("offset", 0, "skip results for -lookup or -related (50 per page)")
	file := flags.String("import", "", "validate and store a practice JSON file")
	enrich := flags.Bool("enrich", false, "add lookup cards to an imported dialogue as a new practice with one ACP review")
	daily := flags.Bool("daily", false, "publish today's planned lessons or fail if incomplete. Follow with -- and an ACP command")
	maintain := flags.Bool("maintain", false, "check today's lesson plan periodically. Follow with -- and an ACP command")
	dailyCalls := flags.Int("daily-calls", 0, "override the per-language daily ACP ceiling for this invocation only (2-200, default two calls per planned lesson plus one spare per lesson, minimum two spares). Calls already spent today still count. Raising the daily limit does not reset retry counts")
	if err := flags.Parse(args); err != nil {
		return err
	}
	actions := 0
	for _, selected := range []bool{tools, *check, *resume, *learningStats, *qualityStats, *pruneUpdates, *backup != "", *restore != "", *serve, *service, *stop, *sync, *hint, *redeliver, *recoverBatches, *lemma != "", *related != "", *file != "", *daily, *maintain} {
		if selected {
			actions++
		}
	}
	if actions != 1 || *path == "" || (*lang != "en" && *lang != "ja") ||
		((*daily || *maintain) && flags.NArg() == 0) || (flags.NArg() > 0 && !*daily && !*maintain && !*service && *file == "") {
		flags.Usage()
		return errors.New("select exactly one operation, with an adapter command only for -daily, -maintain, -run or -import")
	}
	if *cue != "" && *lemma == "" {
		return errors.New("-cue requires -lookup")
	}
	explicit := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { explicit[f.Name] = true })
	if *hint {
		if len(explicit) != 2 || !explicit["project"] {
			return errors.New("use -send-hint with only an explicit -project")
		}
		receipt, err := relay.SendHint(ctx, *project)
		if err != nil {
			return fmt.Errorf("FCM sync hint not confirmed: %s", serviceError(err))
		}
		fmt.Println("FCM accepted sync hint:", receipt)
		return nil
	}
	if *service {
		if !explicit["db"] || !explicit["project"] || !explicit["owner"] || strings.TrimSpace(*project) == "" || strings.TrimSpace(*owner) == "" {
			return errors.New("-run requires explicit -db, -project and -owner")
		}
		if explicit["lang"] {
			return errors.New("-run manages both languages. Omit -lang")
		}
		if flags.NArg() > 0 && args[len(args)-flags.NArg()-1] != "--" {
			return errors.New("-run requires -- before the ACP command")
		}
	}
	if *stop && !explicit["db"] {
		return errors.New("-stop requires explicit -db")
	}
	if *enrich && (*file == "" || !explicit["db"] || flags.NArg() == 0) {
		return errors.New("-enrich requires -import, explicit -db and an ACP command")
	}
	if *file != "" && explicit["lang"] {
		return errors.New("-import reads lang from the practice JSON. Omit -lang")
	}
	if explicit["daily-calls"] && ((!*daily && !*maintain) || *dailyCalls < 2 || *dailyCalls > 200) {
		return errors.New("-daily-calls requires -daily or -maintain and a value from 2 to 200")
	}
	if *offset < 0 || (*offset > 0 && *lemma == "" && *related == "") {
		return errors.New("-offset must be nonnegative and used with -lookup or -related")
	}
	if *resume && (!explicit["db"] || !explicit["confirm-en"] || !explicit["confirm-ja"]) {
		return errors.New("-resume-generation requires explicit -db, -confirm-en and -confirm-ja")
	}
	if !*resume && (explicit["confirm-en"] || explicit["confirm-ja"]) {
		return errors.New("setting confirmations require -resume-generation")
	}
	if *redeliver && (!explicit["db"] || !explicit["project"] || !explicit["owner"] || strings.TrimSpace(*owner) == "") {
		return errors.New("-redeliver-unread requires explicit -db, -project and -owner; stop the PC service first")
	}
	if *stop {
		return stopService(ctx, *path)
	}
	if *replaceRecovery && !*recoverBatches {
		return errors.New("-replace-recovery requires -recover-batches")
	}
	if *recoverBatches && (!explicit["db"] || !explicit["project"] || !explicit["owner"] || strings.TrimSpace(*owner) == "" || strings.TrimSpace(*project) == "") {
		return errors.New("-recover-batches requires explicit -db, -project and -owner")
	}
	if *redeliver || *recoverBatches || *resume || *service {
		info, err := os.Stat(*path)
		if err != nil {
			return fmt.Errorf("existing -db required: %w", err)
		}
		if !info.Mode().IsRegular() {
			return errors.New("-db must be an existing SQLite file")
		}
		if *service && info.Size() == 0 {
			return errors.New("-run requires an initialized study database")
		}
	}
	if (*sync || *serve) && strings.HasPrefix(*project, "demo-") && !explicit["db"] {
		return errors.New("demo sync requires an explicit -db")
	}
	if (*sync || *serve) && strings.TrimSpace(*owner) == "" {
		if !strings.HasPrefix(*project, "demo-") {
			return errors.New("specify -owner for non-demo projects")
		}
		*owner = "study-owner"
	}
	if *learningStats {
		db, err := database.OpenReadOnly(ctx, *path)
		if err != nil {
			return err
		}
		defer db.Close()
		stats, err := learner.LearningStats(ctx, db, *lang)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(stats)
	}
	if *pruneUpdates {
		if !explicit["db"] || len(explicit) != 2 {
			return errors.New("use -prune-update-backups with only an explicit -db")
		}
		return database.PruneUpdateBackups(ctx, *path)
	}
	if *backup != "" {
		return database.Backup(ctx, *path, *backup)
	}
	if *restore != "" {
		if !explicit["db"] {
			return errors.New("specify a new -db file for restore")
		}
		if err := database.Restore(ctx, *restore, *path); err != nil {
			return err
		}
		fmt.Println(publication.ErrRestored)
		return nil
	}
	var lex *sql.DB
	if tools || *lemma != "" || *related != "" || *file != "" {
		lex, err = database.OpenLexicon(ctx, *lexicon)
		if err != nil {
			return err
		}
		defer lex.Close()
		if tools {
			var input *review.Input
			if reviewPath != "" {
				data, err := os.ReadFile(reviewPath)
				if err != nil {
					return err
				}
				input = &review.Input{}
				if err = json.Unmarshal(data, input); err != nil {
					return err
				}
			}
			return studytools.ServeTools(ctx, lex, input)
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
	if *service {
		serviceCtx, closeService, err := startService(ctx, *path)
		if err != nil {
			return err
		}
		defer func() {
			if result != nil && !errors.Is(result, context.Canceled) {
				slog.Error("study service stopped", "error", result)
				result = errors.New("study service stopped; check the service log")
			}
			closeService()
		}()
		ctx = serviceCtx
	} else if !*check && !*qualityStats {
		// Manual sync and generation can run together, but neither may
		// bypass the integrated service's fresh-settings requirement.
		lock, err := lockDatabase(*path, *recoverBatches)
		if err != nil {
			return err
		}
		defer lock.Close()
	}
	db, err := database.Open(ctx, *path)
	if err != nil {
		return err
	}
	defer db.Close()
	if *recoverBatches {
		complete, err := relay.RecoverBatches(ctx, db, *project, *owner, *replaceRecovery)
		if err != nil {
			return err
		}
		if complete {
			fmt.Println("PC batch recovery complete")
		} else {
			fmt.Println("PC batch recovery waiting: sync the original phone, then repeat this command")
		}
		return nil
	}
	if *sync || *serve || *service || *redeliver || *resume || *daily || *maintain {
		var waiting bool
		if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM pc_recovery WHERE finished=0) OR EXISTS(SELECT 1 FROM pc_restore_guard)").Scan(&waiting); err != nil {
			return err
		}
		if waiting {
			return errors.New("PC recovery pending: finish -recover-batches before resuming")
		}
	}
	if *daily || *maintain || *service {
		var closeMetrics func()
		ctx, closeMetrics = metrics.Start(ctx)
		defer closeMetrics()
	}
	switch {
	case *resume:
		after, err := publication.ResumeGeneration(ctx, db, time.Now().Format(time.DateOnly), en.Generation, ja.Generation)
		if err != nil {
			return err
		}
		fmt.Printf("Generation confirmed. Fresh plans may start after %s.\n", after)
		return nil
	case *daily || *maintain:
		generate := lessonAdapter(flags.Args(), *lexicon)
		if *maintain {
			return maintainStock(ctx, db, *lexicon, *lang, *dailyCalls, generate)
		}
		source := maintenanceSource(*dailyCalls, generate, nil)
		day, err := runDaily(ctx, db, *lexicon, *lang, source)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return errors.New("daily publication interrupted")
			}
			return err
		}
		status, err := dailyStatus(ctx, db, *lang, day, *dailyCalls)
		if err != nil {
			return err
		}
		fmt.Println(status)
		return nil
	case *service:
		return runService(ctx, db, *path, *project, *owner, *lexicon, flags.Args())
	case *serve:
		return relay.Run(ctx, db, *project, *owner)
	case *sync:
		return relay.Sync(ctx, db, *project, *owner)
	case *redeliver:
		result, err := relay.RedeliverUnread(ctx, db, *project, *owner)
		fmt.Printf("requeued=%d restored=%d released=%d already_pending=%d\n", result.Requeued, result.Restored, result.Released, result.AlreadyPending)
		return err
	case *file != "":
		src, err := os.Open(*file)
		if err != nil {
			return err
		}
		defer src.Close()
		var request func(context.Context, string) (string, error)
		if flags.NArg() > 0 {
			request = modelAdapter(flags.Args(), *lexicon).Generate
		}
		if *enrich {
			return importer.Enrich(ctx, db, lex, src, request)
		}
		return importer.Import(ctx, db, lex, src, request)
	case *qualityStats:
		stats, err := publication.StageStats(ctx, db, *lang)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(stats)
	case *check:
		day := time.Now().Format(time.DateOnly)
		if err := printSettings(ctx, db, day, os.Stdout); err != nil {
			return err
		}
		for _, language := range []string{"en", "ja"} {
			status, err := dailyStatus(ctx, db, language, day, 0)
			if err != nil {
				return err
			}
			fmt.Println(status)
		}
	}
	return nil
}

func dailyStatus(ctx context.Context, db *sql.DB, lang, day string, limit int) (string, error) {
	n, err := learner.Unread(ctx, db, lang)
	if err != nil {
		return "", err
	}
	plan, err := publication.DailyPlan(ctx, db, lang, day)
	if err != nil {
		return "", err
	}
	if plan == nil {
		return fmt.Sprintf("%s unread: %d\n%s daily for %s: not started", lang, n, day, lang), nil
	}
	progress, err := dailyProgress(ctx, db, lang, plan, limit)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s unread: %d\n%s", lang, n, progress), nil
}
