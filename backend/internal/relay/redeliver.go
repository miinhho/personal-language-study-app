package relay

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// RedeliveryResult reports work completed before any failure. A requeued
// entry remains pending until the ordinary relay observes a fresh ACK.
type RedeliveryResult struct {
	Requeued, Restored, Released, AlreadyPending int
}

// RedeliverUnread is a one-off recovery operation. The caller must stop the
// service and other processes using this database before invoking it.
func RedeliverUnread(ctx context.Context, db *sql.DB, project, uid string) (RedeliveryResult, error) {
	r, closeClient, err := connect(ctx, db, project, uid)
	if err != nil {
		return RedeliveryResult{}, err
	}
	defer closeClient()
	return r.redeliverUnread(ctx)
}

func (r relay) redeliverUnread(ctx context.Context) (RedeliveryResult, error) {
	var result RedeliveryResult
	var after string
	var failures []error
	active := sync.OnceValues(func() (bool, error) { return r.downlinkActive(ctx) })
	for {
		p, err := delivery.NextUnreadAcknowledged(ctx, r.db, after)
		if err != nil {
			return result, errors.Join(append(failures, err)...)
		}
		if p == nil {
			return result, errors.Join(failures...)
		}
		after = p.ID
		expected, err := practiceEnvelope(p.ID, p.Payload)
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", p.ID, err))
			continue
		}
		enabled, err := active()
		if err != nil {
			return result, errors.Join(append(failures, err)...)
		}
		if enabled {
			id, err := r.requeueDownlink(ctx, *p)
			if err != nil {
				failures = append(failures, fmt.Errorf("%s: requeue: %w", p.ID, err))
				continue
			}
			result.Requeued++
			call, cancel := context.WithTimeout(ctx, 15*time.Second)
			_, err = r.publishDownlink(call, id, p.ID, expected, true)
			cancel()
			if err != nil {
				// Normal delivery retries using the committed attempt ID.
				failures = append(failures, fmt.Errorf("%s: %w", p.ID, err))
			} else {
				result.Restored++
			}
			continue
		}
		call, cancel := context.WithTimeout(ctx, 15*time.Second)
		state, err := r.releaseForRedelivery(call, p.ID, expected)
		cancel()
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", p.ID, err))
			continue
		}
		// Remote changes precede the local update. If this fails, a later run
		// recognizes the matching unacknowledged document and resumes safely.
		changed, err := delivery.RequeueAcknowledged(ctx, r.db, *p)
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: requeue: %w", p.ID, err))
			continue
		}
		if !changed {
			failures = append(failures, fmt.Errorf("%s: local ACK or unread state changed", p.ID))
			continue
		}
		result.Requeued++
		switch state {
		case created:
			result.Restored++
		case confirmed:
			result.Released++
		case waiting:
			result.AlreadyPending++
		}
	}
}

// A previous receipt can still be in Firestore after a crash. Rotate the ID
// in the same transaction as the unread check and leave stale ACKs to expiry.
func (r relay) requeueDownlink(ctx context.Context, p delivery.AcknowledgedPractice) (string, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	changed, err := delivery.RequeueAcknowledged(ctx, tx, p)
	if err != nil {
		return "", err
	}
	if !changed {
		return "", errors.New("local ACK or unread state changed")
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM downlink_v2 WHERE practice=?", p.ID); err != nil {
		return "", err
	}
	id, err := reserveDownlink(ctx, tx, p.ID, p.Payload)
	if err != nil {
		return "", err
	}
	return id, tx.Commit()
}

// releaseForRedelivery never overwrites a different payload or an invalid
// envelope. Preconditions protect against a concurrent ACK or deletion.
func (r relay) releaseForRedelivery(ctx context.Context, id string, expected envelope) (deliveryState, error) {
	ref := r.user.Collection("practices").Doc(id)
	doc, err := ref.Get(ctx)
	if status.Code(err) == codes.NotFound {
		_, err = ref.Create(ctx, expected)
		return created, err
	}
	if err != nil {
		return waiting, err
	}
	msg, ok := readEnvelope(doc.Data(), expected.Version)
	if !ok || msg.Payload != expected.Payload {
		return waiting, errors.New("remote practice envelope or payload differs")
	}
	if !msg.Acked {
		// A previous interrupted recovery may already have released it.
		return waiting, nil
	}
	_, err = ref.Update(ctx, []firestore.Update{{Path: "acked", Value: false}}, firestore.LastUpdateTime(doc.UpdateTime))
	return confirmed, err
}
