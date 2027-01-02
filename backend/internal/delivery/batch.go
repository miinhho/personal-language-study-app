package delivery

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// An activity-only envelope has a batch number but consumes no event sequence.
type uplinkBatch struct {
	Stream   string           `json:"stream"`
	Number   int64            `json:"batchNo"`
	Records  []jsontext.Value `json:"records"`
	Activity map[string]int64 `json:"activityMax"`
}

var streamID = regexp.MustCompile("^[0-9a-f]{32}$")
var ErrBatchGap = fmt.Errorf("%w: waiting for previous batch", ErrIncompleteRestore)

// BatchHead is the last committed batch, excluding later arrivals held for a gap.
func BatchHead(ctx context.Context, db *sql.DB, stream string) (through int64, digest string, err error) {
	err = db.QueryRowContext(ctx, `SELECT batch_no,digest FROM uplink_batches
        WHERE stream=? AND pending IS NULL ORDER BY batch_no DESC LIMIT 1`, stream).Scan(&through, &digest)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", nil
	}
	return through, digest, err
}

func LatestBatchStream(ctx context.Context, db *sql.DB) (string, error) {
	var stream string
	err := db.QueryRowContext(ctx, "SELECT stream FROM uplink_batches WHERE pending IS NULL ORDER BY rowid DESC LIMIT 1").Scan(&stream)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return stream, err
}

func CheckBatchGaps(ctx context.Context, db eventReader) error {
	var gap bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM uplink_batches WHERE last_sequence IS NULL)").Scan(&gap); err != nil {
		return err
	}
	if gap {
		return ErrBatchGap
	}
	return nil
}

// StoreBatch returns success only for an applied batch. Persist later arrivals
// without exposing their effects to either the lesson planner or a restore.
func StoreBatch(ctx context.Context, db *sql.DB, id, payload, digest string) error {
	var b uplinkBatch
	sum := sha256.Sum256([]byte(payload))
	if len(payload) > 2<<20 || digest != hex.EncodeToString(sum[:]) ||
		json.Unmarshal([]byte(payload), &b, json.RejectUnknownMembers(true)) != nil ||
		!streamID.MatchString(b.Stream) || b.Number < 1 || id != fmt.Sprintf("%s-%d", b.Stream, b.Number) ||
		b.Records == nil || b.Activity == nil || len(b.Records)+len(b.Activity) == 0 {
		return fmt.Errorf("%w: invalid batch envelope", ErrInvalidEvent)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var known string
	var applied bool
	err = tx.QueryRowContext(ctx, `SELECT digest,pending IS NULL FROM uplink_batches
        WHERE stream=? AND batch_no=?`, b.Stream, b.Number).Scan(&known, &applied)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil && known != digest {
		return fmt.Errorf("%w: batch ID reused", ErrInvalidEvent)
	}
	if applied {
		return nil
	}

	var head, sequence int64
	err = tx.QueryRowContext(ctx, `SELECT batch_no,last_sequence FROM uplink_batches
        WHERE stream=? AND pending IS NULL ORDER BY batch_no DESC LIMIT 1`, b.Stream).Scan(&head, &sequence)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if b.Number != head+1 {
		if known == "" {
			if _, err := tx.ExecContext(ctx, `INSERT INTO uplink_batches(stream,batch_no,digest,pending)
                VALUES(?,?,?,?)`, b.Stream, b.Number, digest, payload); err != nil {
				return err
			}
			if err := tx.Commit(); err != nil {
				return err
			}
		}
		return ErrBatchGap
	}
	if head == 0 {
		var reused bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM events WHERE json_extract(payload,'$.stream')=?)`, b.Stream).Scan(&reused); err != nil {
			return err
		}
		if reused {
			return fmt.Errorf("%w: reused legacy stream", ErrInvalidEvent)
		}
	}
	received := time.Now().UnixMilli()
	for _, raw := range b.Records {
		sequence++
		e, err := wire.DecodeEvent(raw)
		if err != nil || e.Stream == nil || *e.Stream != b.Stream || e.Sequence == nil || *e.Sequence != sequence || e.Kind == "lookup" {
			return fmt.Errorf("%w: bad event at sequence %d", ErrInvalidEvent, sequence)
		}
		if err := ValidateEvent(ctx, tx, e); err != nil {
			return err
		}
		if err := validateDependencies(ctx, tx, e); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO events(id,payload,received_at) VALUES(?,?,?) ON CONFLICT(id) DO NOTHING`, e.ID, string(raw), received)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n != 1 {
			return fmt.Errorf("%w: reused event ID", ErrInvalidEvent)
		}
	}
	for practice, at := range b.Activity {
		if at <= 0 {
			return fmt.Errorf("%w: invalid activity timestamp", ErrInvalidEvent)
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO practice_activity(practice,last_at)
            SELECT id,? FROM practices WHERE id=?
            ON CONFLICT(practice) DO UPDATE SET last_at=max(last_at,excluded.last_at)`, at, practice)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n != 1 {
			return fmt.Errorf("%w: unknown activity practice", ErrInvalidEvent)
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO uplink_batches(stream,batch_no,digest,last_sequence)
        VALUES(?,?,?,?) ON CONFLICT(stream,batch_no) DO UPDATE
        SET last_sequence=excluded.last_sequence,pending=NULL`, b.Stream, b.Number, digest, sequence)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// Unlike v1 singleton deliveries, compact records are strictly ordered. A
// dependent record without its parent would make an acknowledged backup
// impossible to replay after the phone has been replaced.
func validateDependencies(ctx context.Context, tx *sql.Tx, e wire.Event) error {
	if (e.Kind == "collect" || e.Kind == "grade") && e.Memory.Direction != "recognition" {
		return fmt.Errorf("%w: unsupported direction", ErrInvalidEvent)
	}
	if e.Kind == "collect" {
		return validateCollection(ctx, tx, e)
	}
	word := e.WordID
	if e.Folder != nil && len(e.Folder.WordIDs) > 0 {
		word = e.Folder.WordIDs[0]
	}
	if word != "" && e.Kind != "collect" {
		var found bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM events WHERE word=? AND kind='collect' AND lang=? AND (? OR json_extract(payload,'$.kanji') IS NULL))`, word, e.Lang, e.Kind == "grade").Scan(&found); err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("%w: unknown word", ErrInvalidEvent)
		}
	}
	if e.Kind == "folder" {
		var conflict bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS(
            SELECT 1 FROM events f WHERE f.kind='folder' AND (
                json_extract(f.payload,'$.folder.id')=? OR
                (f.lang=? AND json_extract(f.payload,'$.folder.name')=? AND NOT EXISTS(
                    SELECT 1 FROM events d WHERE d.kind='deleteFolder'
                    AND json_extract(d.payload,'$.folderId')=json_extract(f.payload,'$.folder.id')
                ))
            ))`, e.Folder.ID, e.Lang, e.Folder.Name).Scan(&conflict)
		if err != nil {
			return err
		}
		if conflict {
			return fmt.Errorf("%w: duplicate folder", ErrInvalidEvent)
		}
	}
	if e.FolderID != "" {
		var member bool
		err := tx.QueryRowContext(ctx, `SELECT
            coalesce(json_extract(payload,'$.folder.wordIds[0]')=?3,0) +
            (SELECT coalesce(sum(CASE WHEN kind='addMember' THEN 1 ELSE -1 END),0)
                FROM events WHERE kind IN ('addMember','removeMember') AND word=?3 AND json_extract(payload,'$.folderId')=?2)
            FROM events WHERE lang=?1 AND kind='folder' AND json_extract(payload,'$.folder.id')=?2
            AND NOT EXISTS(SELECT 1 FROM events WHERE kind='deleteFolder' AND json_extract(payload,'$.folderId')=?2)`,
			e.Lang, e.FolderID, word).Scan(&member)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: unknown folder", ErrInvalidEvent)
		}
		if err != nil {
			return err
		}
		if (e.Kind == "removeMember" && !member) || (e.Kind == "addMember" && member) {
			return fmt.Errorf("%w: inconsistent membership", ErrInvalidEvent)
		}
	}
	return nil
}

// Match restore order even when v1 arrivals were out of order.
const wordHistoryOrder = ` ORDER BY (SELECT min(s.rowid) FROM events s WHERE
            json_extract(s.payload,'$.stream')=json_extract(e.payload,'$.stream')),
            json_extract(e.payload,'$.sequence'),e.occurred_at,e.id`

// Only the first source determines the word's unique key on Android.
// Later contextual sources may have a different sense.
func validateNewWord(ctx context.Context, tx *sql.Tx, e wire.Event) error {
	var duplicate bool
	if e.Kanji != nil {
		err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM events
            WHERE kind='collect' AND lang='ja' AND json_extract(payload,'$.kanji.glyph')=?)`, e.Kanji.Glyph).Scan(&duplicate)
		if err != nil {
			return err
		}
		if duplicate {
			return fmt.Errorf("%w: duplicate kanji", ErrInvalidEvent)
		}
		return nil
	}
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(
        SELECT 1 FROM events candidate WHERE kind='collect' AND lang=?
        AND json_extract(payload,'$.kanji') IS NULL
        AND json_extract(payload,'$.source.usage.lemma')=?
        AND json_extract(payload,'$.source.usage.sense')=?
        AND candidate.id=(SELECT e.id FROM events e
            WHERE e.word=candidate.word AND e.kind='collect'`+wordHistoryOrder+` LIMIT 1))`,
		e.Lang, e.Source.Usage.Lemma, e.Source.Usage.Sense).Scan(&duplicate)
	if err != nil {
		return err
	}
	if duplicate {
		return fmt.Errorf("%w: duplicate word", ErrInvalidEvent)
	}
	return nil
}

func validateCollection(ctx context.Context, tx *sql.Tx, e wire.Event) error {
	rows, err := tx.QueryContext(ctx, `SELECT payload FROM events e
        WHERE word=? AND kind IN ('collect','grade')`+wordHistoryOrder, e.WordID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var current *wire.Memory
	src := e.Source
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			return err
		}
		old, err := wire.DecodeEvent(payload)
		if err != nil {
			return fmt.Errorf("%w: invalid word history", ErrInvalidEvent)
		}
		if current == nil {
			if old.Kind != "collect" || old.Lang != e.Lang || !sameCard(old, e) {
				return fmt.Errorf("%w: inconsistent word", ErrInvalidEvent)
			}
		}
		if prior := old.Source; prior != nil && prior.PracticeID == src.PracticeID && prior.Line == src.Line &&
			prior.Usage.Start == src.Usage.Start && prior.Usage.End == src.Usage.End {
			return fmt.Errorf("%w: duplicate word source", ErrInvalidEvent)
		}
		current = old.Memory
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if (current == nil && e.Memory.LastReview != nil) || (current != nil && !reflect.DeepEqual(current, e.Memory)) {
		return fmt.Errorf("%w: inconsistent review state", ErrInvalidEvent)
	}
	if current == nil {
		return validateNewWord(ctx, tx, e)
	}
	return nil
}

func sameCard(old, incoming wire.Event) bool {
	if old.Kanji != nil || incoming.Kanji != nil {
		return old.Kanji != nil && incoming.Kanji != nil && old.Kanji.Glyph == incoming.Kanji.Glyph
	}
	first, next := old.Source, incoming.Source
	a, b := first.Usage, next.Usage
	if a.Lemma != b.Lemma {
		return false
	}
	if a.Sense == b.Sense {
		return true
	}
	kind, _, _ := strings.Cut(b.Sense, ":")
	return (kind == "chunk" || kind == "manual") && strings.HasPrefix(a.Sense, kind+":"+next.PracticeID+":") && a.Meaning == b.Meaning
}
