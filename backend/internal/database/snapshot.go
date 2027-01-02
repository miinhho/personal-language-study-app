package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Backup includes committed WAL changes without opening the source for migration.
func Backup(ctx context.Context, source, destination string) error {
	return snapshot(ctx, source, destination, false)
}

// Restore prepares a separate database. A running service keeps its original file.
func Restore(ctx context.Context, source, destination string) error {
	return snapshot(ctx, source, destination, true)
}

func snapshot(ctx context.Context, source, destination string, restore bool) error {
	src, err := filepath.Abs(source)
	if err != nil {
		return err
	}
	info, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("snapshot source: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return errors.New("expected a nonempty study database")
	}
	dst, err := filepath.Abs(destination)
	if err != nil {
		return err
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal", ""} {
		if suffix != "" && strings.HasSuffix(strings.ToLower(dst), suffix) {
			return errors.New("destination cannot be a SQLite sidecar")
		}
		if _, err := os.Lstat(dst + suffix); !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("choose an unused destination: %s", dst+suffix)
		}
	}
	db, err := connect(src, "mode=ro&_busy_timeout=5000")
	if err != nil {
		return err
	}
	defer db.Close()
	if err := studySchema(ctx, db); err != nil {
		return fmt.Errorf("invalid study database: %w", err)
	}
	dir, err := os.MkdirTemp(filepath.Dir(dst), ".study-snapshot-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	staged := filepath.Join(dir, "snapshot.sqlite")
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", staged); err != nil {
		return fmt.Errorf("create snapshot: %w", err)
	}
	if err := prepareSnapshot(ctx, staged, restore); err != nil {
		return fmt.Errorf("validate snapshot: %w", err)
	}
	if err := os.Chmod(staged, 0600); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Unlike Rename on Unix, Link fails if another writer just claimed dst.
	return os.Link(staged, dst)
}

func studySchema(ctx context.Context, db *sql.DB) error {
	if err := rejectDictionary(ctx, db); err != nil {
		return err
	}
	// Resolve the original schema before asking Goose for a version. A foreign
	// file must never trigger initialization of a migration table.
	rows, err := db.QueryContext(ctx, `SELECT
        s.id, s.category, s.description,
        p.id, p.lang, p.title, p.situation, p.created_at, p.fingerprint,
        t.practice, t.tag,
        u.practice, u.line, u.mine, u.original, u.translation, u.reading,
        x.practice, x.line, x.start_unit, x.end_unit, x.surface, x.lemma, x.sense, x.meaning,
        o.id, o.payload, o.created_at, o.acked_at, o.attempts, o.next_attempt,
        e.id, e.payload, e.received_at, e.kind, e.lang, e.occurred_at, e.practice, e.word,
        g.id, g.version_id, g.is_applied, g.tstamp,
        c.practice, c.line, c.start_unit, c.end_unit, c.surface, c.lemma, c.sense, c.meaning,
        l.lang, l.owner, l.expires_at, r.lang, r.payload,
        b.lang, b.day, b.calls, h.id, h.lang, h.run_id, h.stage, h.payload, h.truncated, h.created_at,
        d.lang, d.day, d.daily, d.unread_limit, d.assignments, d.published,
        f.singleton, f.project, f.uid, z.singleton, z.resume_after
        FROM situations s, practices p, tags t, utterances u, usages x,
             outbox o, events e, goose_db_version g, chunks c, refill_leases l,
             pending_reviews r, daily_call_budget b, generation_history h,
             daily_plans d, relay_binding f, generation_recovery z LIMIT 0`)
	if err != nil {
		return fmt.Errorf("unrecognized study data, preserve the original and select a compatible database: %w", err)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	provider, err := migrationProvider(db)
	if err != nil {
		return err
	}
	current, latest, err := provider.GetVersions(ctx)
	if err != nil {
		return err
	}
	if current < 1 || current > latest {
		return fmt.Errorf("unsupported study database version %d (latest %d), preserve the original and select a compatible database", current, latest)
	}
	if current >= 3 {
		rows, err := db.QueryContext(ctx, "SELECT id,payload FROM practice_documents LIMIT 0")
		if err != nil {
			return fmt.Errorf("incomplete practice schema: %w", err)
		}
		if err := rows.Close(); err != nil {
			return err
		}
	}
	if current >= 2 {
		rows, err := db.QueryContext(ctx, `SELECT b.stream,b.batch_no,b.digest,b.last_sequence,b.pending,
			a.practice,a.last_at,c.collection,c.cursor,c.due,d.practice,d.delivery_id,d.digest,d.published_at,
			r.id,r.stream,r.through_seq,r.digest,r.finished,g.singleton
			FROM uplink_batches b, practice_activity a, relay_cleanup c, downlink_v2 d, pc_recovery r, pc_restore_guard g LIMIT 0`)
		if err != nil {
			return fmt.Errorf("incomplete relay schema: %w", err)
		}
		return rows.Close()
	}
	return nil
}

func prepareSnapshot(ctx context.Context, path string, restore bool) error {
	db, err := connect(path, "mode=rw&_foreign_keys=on&_synchronous=FULL")
	if err != nil {
		return err
	}
	defer db.Close()
	if restore {
		if err := migrate(ctx, db); err != nil {
			return err
		}
		// A lease belongs to a process using the source, never the new copy.
		// Pending reviews remain available for a new lease holder to resume.
		if _, err := db.ExecContext(ctx, "DELETE FROM refill_leases"); err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, "INSERT OR REPLACE INTO generation_recovery(singleton,resume_after) VALUES(1,NULL)"); err != nil {
			return err
		}
		// The ordinary mailbox may contain ACKs newer than this snapshot.
		if _, err := db.ExecContext(ctx, "INSERT OR IGNORE INTO pc_restore_guard SELECT 1 WHERE EXISTS (SELECT 1 FROM relay_binding) OR EXISTS (SELECT 1 FROM uplink_batches)"); err != nil {
			return err
		}
	}
	return checkSnapshot(ctx, db)
}

func checkSnapshot(ctx context.Context, db *sql.DB) error {
	var result string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("SQLite integrity check: %s", result)
	}
	var table string
	err := db.QueryRowContext(ctx, "SELECT \"table\" FROM pragma_foreign_key_check LIMIT 1").Scan(&table)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("broken foreign key in %s", table)
}
