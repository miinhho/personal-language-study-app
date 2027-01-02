package relay

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strconv"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var errInvalidDownlinkACK = errors.New("invalid downlink acknowledgment")

func (r relay) downlinkActive(ctx context.Context) (bool, error) {
	call, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	doc, err := r.user.Collection("transport").Doc("current").Get(call)
	if status.Code(err) == codes.NotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	fields := doc.Data()
	active, ok := fields["active"].(bool)
	if !ok || fields["version"] != int64(2) {
		return false, errors.New("unsupported relay negotiation")
	}
	return active, nil
}

func practiceDigest(payload string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(payload)))
}

// The delivery ID is durable before the first network write. Every retry
// reuses this ID; explicit redelivery is the only operation that rotates it.
func reserveDownlink(ctx context.Context, db interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, practice, payload string) (string, error) {
	var token [16]byte
	rand.Read(token[:])
	id := hex.EncodeToString(token[:])
	_, err := db.ExecContext(ctx, `INSERT INTO downlink_v2(practice,delivery_id,digest) VALUES(?,?,?)`,
		practice, id, practiceDigest(payload))
	if err != nil {
		return "", err
	}
	return id, nil
}

func (r relay) routePractice(ctx context.Context, p *delivery.PendingPractice, active func() (bool, error)) (string, bool, error) {
	var id, digest sql.NullString
	err := r.db.QueryRowContext(ctx, `SELECT d.delivery_id,d.digest FROM outbox o
		LEFT JOIN downlink_v2 d ON d.practice=o.id WHERE o.id=? AND o.acked_at IS NULL`, p.ID).Scan(&id, &digest)
	if err != nil {
		return "", false, err
	}
	if id.Valid {
		if digest.String != practiceDigest(p.Payload) {
			return id.String, false, errors.New("changed payload for existing downlink")
		}
		return id.String, false, nil
	}
	// A pre-upgrade attempt may already have reached a v1 client.
	if p.Attempts > 0 {
		return "", false, nil
	}
	enabled, err := active()
	if err != nil || !enabled {
		return "", false, err
	}
	key, err := reserveDownlink(ctx, r.db, p.ID, p.Payload)
	return key, true, err
}

func downlinkBody(practice string, expected envelope) (map[string]any, [][]byte) {
	body := map[string]any{
		"version": int64(2), "acked": false, "digest": practiceDigest(expected.Payload),
		"practiceId": practice, "practiceVersion": int64(expected.Version),
	}
	if len(expected.Payload) <= transferPartBytes {
		body["payload"] = expected.Payload
		return body, nil
	}
	var parts [][]byte
	for data := []byte(expected.Payload); len(data) > 0; {
		n := min(len(data), transferPartBytes)
		parts = append(parts, data[:n])
		data = data[n:]
	}
	body["count"] = int64(len(parts))
	return body, parts
}

func (r relay) publishDownlink(ctx context.Context, id, practice string, expected envelope, fresh bool) (deliveryState, error) {
	ref := r.user.Collection("downlinkV2").Doc(id)
	body, parts := downlinkBody(practice, expected)
	if len(parts) > 8 {
		return waiting, errors.New("downlink exceeds part limit")
	}
	state := created
	if !fresh {
		doc, err := ref.Get(ctx)
		switch {
		case status.Code(err) == codes.NotFound:
			// An ACK may have been committed and removed while this read
			// was in flight. Never recreate an already confirmed delivery.
			done, err := delivery.HasAcknowledgedPractice(ctx, r.db, practice, expected.Payload)
			if err != nil || done {
				return confirmed, err
			}
		case err != nil:
			return waiting, err
		case doc.Data()["acked"] == true:
			return confirmed, r.acceptDownlinkACK(ctx, doc)
		case !reflect.DeepEqual(doc.Data(), body):
			return waiting, errors.New("pending downlink differs from the original")
		default:
			state = waiting
		}
	}
	if state == created {
		batch := r.client.Batch().Create(ref, body)
		for i, part := range parts {
			batch.Create(ref.Collection("parts").Doc(strconv.Itoa(i)), map[string]any{"data": part})
		}
		if _, err := batch.Commit(ctx); err != nil {
			return waiting, err
		}
	}
	_, err := r.db.ExecContext(ctx, `UPDATE downlink_v2 SET published_at=? WHERE delivery_id=?`, time.Now().UnixMilli(), id)
	select {
	case r.downlinkWake <- struct{}{}:
	default:
	}
	return state, err
}

// The join is also the deletion queue: ACKed rows remain until the response
// has been removed. A crash never turns an absent document into an ACK.
func (r relay) confirmDownlink(ctx context.Context, id string, fields map[string]any) (bool, error) {
	_, timestamp := fields["ackedAt"].(time.Time)
	digest, ok := fields["digest"].(string)
	if !timestamp || !ok || len(fields) != 4 || fields["version"] != int64(2) || fields["acked"] != true {
		return false, errInvalidDownlinkACK
	}
	var stored, payload string
	err := r.db.QueryRowContext(ctx, `SELECT d.digest,o.payload FROM downlink_v2 d
		JOIN outbox o ON o.id=d.practice WHERE d.delivery_id=?`, id).Scan(&stored, &payload)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil // stale ACK from an earlier delivery or PC snapshot
	}
	if err != nil {
		return false, err
	}
	if digest != stored || digest != practiceDigest(payload) {
		return false, fmt.Errorf("%w: digest mismatch", errInvalidDownlinkACK)
	}
	_, err = r.db.ExecContext(ctx, `UPDATE outbox SET acked_at=?
		WHERE id=(SELECT practice FROM downlink_v2 WHERE delivery_id=? AND digest=?) AND acked_at IS NULL`,
		time.Now().UnixMilli(), id, digest)
	return err == nil, err
}

func (r relay) acceptDownlinkACK(ctx context.Context, doc *firestore.DocumentSnapshot) error {
	id := doc.Ref.ID
	known, err := r.confirmDownlink(ctx, id, doc.Data())
	if err != nil || !known {
		return err
	}
	_, err = doc.Ref.Delete(ctx, firestore.LastUpdateTime(doc.UpdateTime))
	if err != nil && status.Code(err) != codes.NotFound {
		return err
	}
	return r.forgetDownlink(ctx, id)
}

func (r relay) forgetDownlink(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM downlink_v2 WHERE delivery_id=?", id)
	return err
}

func (r relay) finishDownlinkDeletes(ctx context.Context) error {
	var after string
	for range batchSize {
		var id string
		err := r.db.QueryRowContext(ctx, `SELECT d.delivery_id FROM downlink_v2 d
			JOIN outbox o ON o.id=d.practice WHERE o.acked_at IS NOT NULL AND d.delivery_id>?
			ORDER BY d.delivery_id LIMIT 1`, after).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		doc, err := r.user.Collection("downlinkV2").Doc(id).Get(ctx)
		if status.Code(err) == codes.NotFound {
			err = r.forgetDownlink(ctx, id)
		} else if err == nil {
			err = r.acceptDownlinkACK(ctx, doc)
		}
		if err != nil {
			return err
		}
		after = id
	}
	return nil
}

func (r relay) watchDownlink(ctx context.Context) {
	for delay := time.Second; ctx.Err() == nil; {
		err := r.listenDownlink(ctx)
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			delay = time.Second
			select {
			case <-ctx.Done():
				return
			case <-r.downlinkWake:
			}
			continue
		}
		slog.Warn("retrying practice acknowledgments", "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
			delay = min(delay*2, time.Minute)
		}
	}
}

func (r relay) listenDownlink(ctx context.Context) error {
	var watch *firestore.QuerySnapshotIterator
	for {
		var pending bool
		err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM downlink_v2 d
			JOIN outbox o ON o.id=d.practice WHERE o.acked_at IS NULL AND d.published_at IS NOT NULL)`).Scan(&pending)
		if err != nil || !pending {
			return err
		}
		if watch == nil {
			watch = r.user.Collection("downlinkV2").Where("acked", "==", true).Snapshots(ctx)
			defer watch.Stop()
		}
		snapshot, err := watch.Next()
		if err != nil {
			return err
		}
		for _, change := range snapshot.Changes {
			if change.Kind == firestore.DocumentRemoved {
				continue
			}
			if err := r.acceptDownlinkACK(ctx, change.Doc); err != nil {
				if errors.Is(err, errInvalidDownlinkACK) {
					slog.Warn("ignoring invalid practice acknowledgment", "id", change.Doc.Ref.ID, "error", err)
					continue
				}
				return err
			}
		}
	}
}

// QueueStudy reserves a new V2 delivery even for already opened practices.
// A delayed ACK for the old payload cannot confirm the new supplement.
func QueueStudy(ctx context.Context, tx *sql.Tx, p wire.Practice, payload string) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM downlink_v2 WHERE practice=?", p.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO outbox(id,payload,created_at) VALUES(?,?,?)
        ON CONFLICT(id) DO UPDATE SET payload=excluded.payload,acked_at=NULL,attempts=0,next_attempt=0`,
		p.ID, payload, p.CreatedAt); err != nil {
		return err
	}
	_, err := reserveDownlink(ctx, tx, p.ID, payload)
	return err
}
