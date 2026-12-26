package database

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// Leave room for the Firestore document name, field names and envelope under 1 MiB.
const maxPracticeBytes = 1_000_000

// ErrDuplicatePractice identifies a repeated dialogue, not a storage failure.
var ErrDuplicatePractice = errors.New("duplicate dialogue")

// Save publishes an immutable practice and its delivery record in one transaction.
func Save(ctx context.Context, db *sql.DB, p wire.Practice) error {
	_, err := save(ctx, db, []wire.Practice{p}, "", 0)
	return err
}

// SaveUniqueGeneratedBatch publishes the unique dialogues in a generated batch.
// It consumes the reservation and publishes at most the remaining demand.
// Duplicates are skipped. Other errors roll back the entire batch.
func SaveUniqueGeneratedBatch(ctx context.Context, db *sql.DB, ps []wire.Practice, owner string, target int) (int, error) {
	if owner == "" || target <= 0 {
		return 0, errors.New("missing refill reservation")
	}
	if len(ps) == 0 {
		return 0, errors.New("empty practice batch")
	}
	for _, p := range ps {
		if p.Lang != ps[0].Lang {
			return 0, errors.New("mixed languages in practice batch")
		}
	}
	return save(ctx, db, ps, owner, target)
}

type preparedPractice struct {
	p           wire.Practice
	payload     []byte
	fingerprint string
}

func preparePractice(p wire.Practice) (preparedPractice, error) {
	if err := p.Validate(); err != nil {
		return preparedPractice{}, err
	}
	payload, err := json.Marshal(p)
	if err != nil {
		return preparedPractice{}, err
	}
	if len(payload) > maxPracticeBytes {
		return preparedPractice{}, fmt.Errorf("practice payload is %d bytes, maximum %d", len(payload), maxPracticeBytes)
	}
	digest := sha256.New()
	fmt.Fprintln(digest, p.Lang)
	for _, l := range p.Lines {
		fmt.Fprintln(digest, strings.ToLower(strings.Join(strings.Fields(l.Text), " ")))
	}
	return preparedPractice{p: p, payload: payload, fingerprint: fmt.Sprintf("%x", digest.Sum(nil))}, nil
}

func save(ctx context.Context, db *sql.DB, ps []wire.Practice, owner string, target int) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	saved, err := saveBatch(ctx, tx, ps, ps[0].Lang, owner, target, nil)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return saved, nil
}

// saveBatch shares the publication rules with review completion. Its caller
// owns the transaction, including any pending-review changes.
func saveBatch(ctx context.Context, tx *sql.Tx, ps []wire.Practice, lang, owner string, target int, scenes *scenePublication) (int, error) {
	var first preparedPractice
	var err error
	// Preserve single-practice validation even when stock is already full.
	if len(ps) > 0 {
		first, err = preparePractice(ps[0])
		if err != nil {
			return 0, err
		}
	}
	limit := len(ps)
	if owner != "" {
		// Consume the lease first to take SQLite's writer lock. A timed-out
		// request must not publish after another process has taken its slot.
		var expires int64
		err := tx.QueryRowContext(ctx, "DELETE FROM refill_leases WHERE lang=? AND owner=? RETURNING expires_at",
			lang, owner).Scan(&expires)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && expires <= time.Now().UnixMilli()) {
			return 0, errors.New("refill reservation expired")
		}
		if err != nil {
			return 0, err
		}
		var stock int
		if err := tx.QueryRowContext(ctx, unreadQuery, lang).Scan(&stock); err != nil {
			return 0, err
		}
		if stock >= target {
			return 0, nil
		}
		limit = min(limit, target-stock)
	}
	var saved int
	for i := 0; i < len(ps) && saved < limit; i++ {
		prepared := first
		if i > 0 {
			prepared, err = preparePractice(ps[i])
			if err != nil {
				return 0, err
			}
		}
		if owner != "" {
			// Consuming the lease above acquired the SQLite writer lock. Check
			// before inserting the situation so skipped items leave no orphan.
			var exists bool
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM practices WHERE fingerprint=?)", prepared.fingerprint).Scan(&exists); err != nil {
				return 0, err
			}
			if exists {
				continue
			}
		}
		if err := insertPractice(ctx, tx, prepared); err != nil {
			return 0, err
		}
		if scenes != nil {
			payload, ok := scenes.byPractice[prepared.p.ID]
			if !ok {
				return 0, errors.New("missing published scene")
			}
			var task struct {
				PracticeID string `json:"practiceId"`
			}
			if err := json.Unmarshal([]byte(payload), &task); err != nil || task.PracticeID != prepared.p.ID {
				return 0, errors.New("published scene does not match practice")
			}
			if err := recordStage(ctx, tx, lang, scenes.runID, "published_scene", payload); err != nil {
				return 0, err
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO practice_tasks(practice,payload) VALUES(?,?)", prepared.p.ID, payload); err != nil {
				return 0, err
			}
			scenes.saved = append(scenes.saved, prepared.p)
		}
		saved++
	}
	return saved, nil
}

func insertPractice(ctx context.Context, tx *sql.Tx, prepared preparedPractice) error {
	p, payload := prepared.p, prepared.payload
	var err error
	if _, err = tx.ExecContext(ctx, "INSERT INTO situations(category,description) VALUES(?,?) ON CONFLICT DO NOTHING", p.Category, p.Situation); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO practices(id,lang,title,situation,created_at,fingerprint)
        VALUES(?,?,?,(SELECT id FROM situations WHERE category=? AND description=?),?,?) ON CONFLICT(fingerprint) DO NOTHING`,
		p.ID, p.Lang, p.Title, p.Category, p.Situation, p.CreatedAt, prepared.fingerprint)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrDuplicatePractice
	}
	for _, tag := range p.Tags {
		if _, err = tx.ExecContext(ctx, "INSERT INTO tags VALUES(?,?)", p.ID, tag); err != nil {
			return err
		}
	}
	for i, l := range p.Lines {
		if _, err = tx.ExecContext(ctx, "INSERT INTO utterances VALUES(?,?,?,?,?,?)", p.ID, i, l.Mine, l.Text, l.Translation, l.Reading); err != nil {
			return err
		}
		for _, u := range l.Uses {
			if _, err = tx.ExecContext(ctx, "INSERT INTO usages VALUES(?,?,?,?,?,?,?,?)", p.ID, i, u.Start, u.End, u.Surface, u.Lemma, u.Sense, u.Meaning); err != nil {
				return err
			}
		}
		for _, c := range l.Chunks {
			if _, err = tx.ExecContext(ctx, "INSERT INTO chunks VALUES(?,?,?,?,?,?,?,?)", p.ID, i, c.Start, c.End, c.Surface, c.Lemma, c.Sense, c.Meaning); err != nil {
				return err
			}
		}
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO outbox(id,payload,created_at) VALUES(?,?,?)", p.ID, string(payload), p.CreatedAt); err != nil {
		return err
	}
	return nil
}

// A progress snapshot can arrive before the open event. A bookmark or
// playback event alone is not evidence of opening. Legacy opens use event time.
const openedAt = `CASE WHEN e.kind IN ('open','position','play','repeat','bookmark')
 AND json_type(e.payload,'$.progress.firstAt')='integer'
 AND json_type(e.payload,'$.progress.lastAt')='integer'
 AND json_extract(e.payload,'$.progress.firstAt') BETWEEN 1 AND json_extract(e.payload,'$.progress.lastAt')
 AND json_extract(e.payload,'$.progress.lastAt')<=e.occurred_at
 THEN json_extract(e.payload,'$.progress.firstAt')
 WHEN e.kind='open' THEN coalesce(e.occurred_at,0) END`

const unopened = `NOT EXISTS (SELECT 1 FROM events e WHERE e.practice=p.id AND e.lang=p.lang AND (` + openedAt + `) IS NOT NULL)`
const unreadQuery = `SELECT count(*) FROM practices p WHERE p.lang=? AND ` + unopened

// Unread includes unsent practices. Neither delivery nor bookmarks consume stock.
func Unread(ctx context.Context, db *sql.DB, lang string) (int, error) {
	var n int
	err := db.QueryRowContext(ctx, unreadQuery, lang).Scan(&n)
	return n, err
}
