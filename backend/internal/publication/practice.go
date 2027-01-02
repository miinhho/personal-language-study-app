package publication

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"

	"github.com/miinhho/personal-language-study-app/backend/internal/grammar"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// Leave room for the Firestore document name, field names and envelope under 1 MiB.
const maxPracticeBytes = 1_000_000

// ErrDuplicatePractice identifies a repeated dialogue, not a storage failure.
var ErrDuplicatePractice = errors.New("duplicate dialogue")

// Save publishes an immutable practice and its delivery record in one transaction.
func Save(ctx context.Context, db *sql.DB, p wire.Practice) error {
	prepared, err := preparePractice(p)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := checkDuplicate(ctx, tx, prepared.fingerprint); err != nil {
		return err
	}
	if err := insertPractice(ctx, tx, prepared); err != nil {
		return err
	}
	return tx.Commit()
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
	// Android resolves textbook sources by ID across both languages.
	lesson, err := grammar.Lookup(p.ID)
	if err != nil {
		return preparedPractice{}, err
	}
	if lesson.ID != "" {
		return preparedPractice{}, fmt.Errorf("practice ID %q belongs to a grammar lesson", p.ID)
	}
	payload, err := json.Marshal(p)
	if err != nil {
		return preparedPractice{}, err
	}
	if len(payload) > maxPracticeBytes {
		return preparedPractice{}, fmt.Errorf("practice payload is %d bytes, maximum %d", len(payload), maxPracticeBytes)
	}
	if err := checkCollectTransferSize(p); err != nil {
		return preparedPractice{}, err
	}
	return preparedPractice{p: p, payload: payload, fingerprint: fingerprint(p)}, nil
}

func fingerprint(p wire.Practice) string {
	digest := sha256.New()
	fmt.Fprintln(digest, p.Lang)
	for _, l := range p.Lines {
		fmt.Fprintln(digest, strings.ToLower(strings.Join(strings.Fields(l.Text), " ")))
	}
	return fmt.Sprintf("%x", digest.Sum(nil))
}

// publishReviewed writes one practice and its provenance with the active
// plan. The caller holds the writer lock, so the duplicate check and insert
// cannot race. A duplicate leaves neither an orphan situation nor a scene.
func publishReviewed(ctx context.Context, tx *sql.Tx, p wire.Practice, scene string, unreadLimit int) (bool, error) {
	prepared, err := preparePractice(p)
	if err != nil {
		return false, err
	}
	room, err := availableSlots(ctx, tx, p.Lang, 1, unreadLimit)
	if err != nil {
		return false, err
	}
	if room == 0 {
		return false, errors.New("unread limit reached during publication")
	}
	if err := checkDuplicate(ctx, tx, prepared.fingerprint); err != nil {
		if errors.Is(err, ErrDuplicatePractice) {
			return false, nil
		}
		return false, err
	}
	var task struct {
		PracticeID string `json:"practiceId"`
	}
	if err := json.Unmarshal([]byte(scene), &task); err != nil || task.PracticeID != p.ID {
		return false, errors.New("published scene does not match practice")
	}
	if err := insertPractice(ctx, tx, prepared); err != nil {
		return false, err
	}
	if err := recordStage(ctx, tx, p.Lang, p.ID, "published_scene", scene); err != nil {
		return false, err
	}
	return true, nil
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
	if _, err = tx.ExecContext(ctx, "INSERT INTO practice_documents(id,payload) VALUES(?,?)", p.ID, string(payload)); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO outbox(id,payload,created_at) VALUES(?,?,?)", p.ID, string(payload), p.CreatedAt); err != nil {
		return err
	}
	return nil
}

// AttachStudy leaves every original field intact. Only a first supplement
// may be installed, and its transport must pass normal publication checks.
func AttachStudy(ctx context.Context, tx *sql.Tx, p wire.Practice) (string, error) {
	if p.Study == nil {
		return "", errors.New("missing study supplement")
	}
	if _, err := preparePractice(p); err != nil {
		return "", err
	}
	data, err := json.Marshal(p.Study)
	if err != nil {
		return "", err
	}
	var payload string
	err = tx.QueryRowContext(ctx, `UPDATE practice_documents SET payload=json_set(payload,'$.study',json(?))
 WHERE id=? AND json_type(payload,'$.study') IS NULL RETURNING payload`, string(data), p.ID).Scan(&payload)
	return payload, err
}
