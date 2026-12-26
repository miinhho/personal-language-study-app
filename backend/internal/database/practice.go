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

// Save publishes an immutable practice and its delivery record in one transaction.
func Save(ctx context.Context, db *sql.DB, p wire.Practice) error {
	return save(ctx, db, p, "", 0)
}

// SaveGenerated checks the reservation and remaining demand in the same
// write transaction as publication. Manual imports can run while ACP works.
func SaveGenerated(ctx context.Context, db *sql.DB, p wire.Practice, owner string, target int) error {
	if owner == "" || target <= 0 {
		return errors.New("missing refill reservation")
	}
	return save(ctx, db, p, owner, target)
}

func save(ctx context.Context, db *sql.DB, p wire.Practice, owner string, target int) error {
	if err := p.Validate(); err != nil {
		return err
	}
	payload, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if len(payload) > maxPracticeBytes {
		return fmt.Errorf("practice payload is %d bytes, maximum %d", len(payload), maxPracticeBytes)
	}
	digest := sha256.New()
	fmt.Fprintln(digest, p.Lang)
	for _, l := range p.Lines {
		fmt.Fprintln(digest, strings.ToLower(strings.Join(strings.Fields(l.Text), " ")))
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if owner != "" {
		// Consume the lease first to take SQLite's writer lock. A timed-out
		// request must not publish after another process has taken its slot.
		var expires int64
		err := tx.QueryRowContext(ctx, "DELETE FROM refill_leases WHERE lang=? AND owner=? RETURNING expires_at",
			p.Lang, owner).Scan(&expires)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && expires <= time.Now().UnixMilli()) {
			return errors.New("refill reservation expired")
		}
		if err != nil {
			return err
		}
		var stock int
		if err := tx.QueryRowContext(ctx, unreadQuery, p.Lang).Scan(&stock); err != nil {
			return err
		}
		if stock >= target {
			return tx.Commit()
		}
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO situations(category,description) VALUES(?,?) ON CONFLICT DO NOTHING", p.Category, p.Situation); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO practices(id,lang,title,situation,created_at,fingerprint)
        VALUES(?,?,?,(SELECT id FROM situations WHERE category=? AND description=?),?,?)`,
		p.ID, p.Lang, p.Title, p.Category, p.Situation, p.CreatedAt, fmt.Sprintf("%x", digest.Sum(nil))); err != nil {
		return err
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
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO outbox(id,payload,created_at) VALUES(?,?,?)", p.ID, string(payload), p.CreatedAt); err != nil {
		return err
	}
	return tx.Commit()
}

const unopened = `NOT EXISTS (SELECT 1 FROM events WHERE practice=p.id AND kind='open' AND lang=p.lang)`
const unreadQuery = `SELECT count(*) FROM practices p WHERE p.lang=? AND ` + unopened

// Unread includes unsent practices. Neither delivery nor bookmarks consume stock.
func Unread(ctx context.Context, db *sql.DB, lang string) (int, error) {
	var n int
	err := db.QueryRowContext(ctx, unreadQuery, lang).Scan(&n)
	return n, err
}
