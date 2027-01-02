package delivery

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

var ErrIncompleteRestore = errors.New("incomplete or conflicting study event sequence")

// A new request from an updated phone is required. Replaying the same
// request cannot make a compacted history compatible with a V1 client.
var ErrLegacyRestore = fmt.Errorf("%w: update phone to restore compacted history", ErrIncompleteRestore)

// Capture only keys in one SQLite snapshot. Practice and event payloads are
// immutable, so a slow network never holds the single connection or requires
// buffering a user's full study history in memory. A practice without a
// source document fails the scan instead of silently disappearing from the backup.
//
// New device streams are ordered by first arrival on this PC. A device which
// restored the previous one may have a slower clock. Inside a stream, only the
// sender's commit sequence matters. Older apps only supplied an event time.
const restoreOrder = `
WITH history AS (
  SELECT id, occurred_at, json_extract(payload,'$.stream') AS stream,
         json_extract(payload,'$.sequence') AS seq,
         min(rowid) OVER (PARTITION BY json_extract(payload,'$.stream')) AS first_seen
    FROM events
)
SELECT o.id, 0 AS is_event, NULL AS stream, NULL AS seq, 0 AS epoch, p.created_at AS at
  FROM practices p LEFT JOIN practice_documents o ON o.id=p.id
UNION ALL
SELECT id, 1, stream, seq, CASE WHEN stream IS NULL THEN 0 ELSE first_seen END, occurred_at
  FROM history
ORDER BY is_event, epoch, seq, at, id`

type restoreRecord struct {
	id    string
	event bool
}

func restoreKeys(ctx context.Context, db *sql.DB, version int64) ([]restoreRecord, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	// V1 has no concept of compacted local-only history. Check this in
	// the same snapshot as the keys, including activity-only batches.
	if version == 1 {
		var batches bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM uplink_batches)").Scan(&batches); err != nil {
			return nil, err
		}
		if batches {
			return nil, ErrLegacyRestore
		}
	} else if version != 2 {
		return nil, ErrIncompleteRestore
	}
	if err := CheckBatchGaps(ctx, tx); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, restoreOrder)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var records []restoreRecord
	var last string
	var next int64
	for rows.Next() {
		var record restoreRecord
		var stream sql.NullString
		var sequence sql.NullInt64
		var epoch, at int64
		if err := rows.Scan(&record.id, &record.event, &stream, &sequence, &epoch, &at); err != nil {
			return nil, err
		}
		if stream.String != last {
			last, next = stream.String, 1
		}
		if stream.Valid != sequence.Valid || stream.Valid && sequence.Int64 != next {
			return nil, ErrIncompleteRestore
		}
		next++
		records = append(records, record)
	}
	return records, rows.Err()
}

// Restore emits complete, compact JSON lines including the final newline.
// The caller must not publish a manifest if a record is missing or invalid.
func Restore(ctx context.Context, db *sql.DB, emit func([]byte) error) error {
	return RestoreVersion(ctx, db, 2, emit)
}

// RestoreVersion checks client capabilities before exposing a snapshot.
func RestoreVersion(ctx context.Context, db *sql.DB, version int64, emit func([]byte) error) error {
	records, err := restoreKeys(ctx, db, version)
	if err != nil {
		return err
	}
	for _, record := range records {
		query := `SELECT json_object('practice', json(payload)) FROM practice_documents WHERE id=? AND json_extract(payload,'$.id')=id`
		if record.event {
			query = `SELECT json_object('event', json(payload)) FROM events WHERE id=? AND json_extract(payload,'$.id')=id`
		}
		var data []byte
		if err := db.QueryRowContext(ctx, query, record.id).Scan(&data); err != nil {
			return fmt.Errorf("read restore record: %w", err)
		}
		if err := emit(append(data, '\n')); err != nil {
			return err
		}
	}
	return nil
}
