package relay

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"regexp"
	"strconv"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
)

var restoreID = regexp.MustCompile("^[0-9a-f]{32}$")

const restoreTTL = 7 * 24 * time.Hour

// A live query avoids polling an empty collection. Reopen periodically so
// abandoned requests expire even when the client never reconnects.
func (r relay) watchRestores(ctx context.Context, refresh func() error) {
	for delay := time.Second; ctx.Err() == nil; delay = min(2*delay, 5*time.Minute) {
		watch, cancel := context.WithTimeout(ctx, 12*time.Hour)
		err := r.listenRestores(watch, refresh)
		expired := watch.Err() != nil
		cancel()
		if expired {
			delay = time.Second
			continue
		}
		slog.Warn("retrying study restore", "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func (r relay) listenRestores(ctx context.Context, refresh func() error) error {
	watch := r.user.Collection("restores").Snapshots(ctx)
	defer watch.Stop()
	for {
		snapshot, err := watch.Next()
		if err != nil {
			return err
		}
		var failed error
		for _, change := range snapshot.Changes {
			if change.Kind == firestore.DocumentRemoved {
				continue
			}
			// Ignore our own intermediate upload marker. Initial snapshots
			// always deliver DocumentAdded, including after a PC restart.
			fields := change.Doc.Data()
			if change.Kind == firestore.DocumentModified && fields["status"] == "requested" &&
				(fields["upload"] != nil || fields["issue"] != nil) {
				continue
			}
			// Stay subscribed for an upgraded request. Reopening would
			// repeatedly read the same unsupported request and both queues.
			if err := r.restore(ctx, change.Doc, refresh); err != nil && !errors.Is(err, delivery.ErrLegacyRestore) {
				failed = err
			}
		}
		if failed != nil {
			return failed
		}
	}
}

func (r relay) restore(ctx context.Context, doc *firestore.DocumentSnapshot, refresh func() error) error {
	fields := doc.Data()
	requested, ok := fields["requestedAt"].(time.Time)
	if !ok || (fields["version"] != int64(1) && fields["version"] != int64(2)) || !restoreID.MatchString(doc.Ref.ID) {
		return nil
	}
	state, _ := fields["status"].(string)
	switch state {
	case "done", "cancelled", "expired":
		return r.clearRestore(ctx, doc)
	case "ready", "requested":
		if !doc.ReadTime.Before(requested.Add(restoreTTL)) {
			// Invalidate first. No uploader can publish after this point.
			if _, err := doc.Ref.Update(ctx, []firestore.Update{
				{Path: "status", Value: "expired"}, {Path: "upload", Value: firestore.Delete},
			}, firestore.LastUpdateTime(doc.UpdateTime)); err != nil {
				return err
			}
			current, err := doc.Ref.Get(ctx)
			if err != nil {
				return err
			}
			return r.clearRestore(ctx, current)
		}
	}
	if state != "requested" {
		return nil
	}
	err := refresh()
	if err == nil {
		err = r.publishRestore(ctx, doc)
	}
	if err != nil {
		// Flag the blocked request once, without turning a missing event
		// into a permanent failure. The next successful pass clears it.
		if fields["issue"] != "incomplete" &&
			(errors.Is(err, delivery.ErrIncompleteRestore) || errors.Is(err, delivery.ErrInvalidEvent)) {
			_, updateErr := doc.Ref.Update(ctx, []firestore.Update{
				{Path: "issue", Value: "incomplete"},
			}, firestore.LastUpdateTime(doc.UpdateTime))
			if updateErr != nil {
				return updateErr
			}
		}
		return err
	}
	if r.notifyProject != "" {
		if _, err := SendHint(ctx, r.notifyProject); err != nil {
			slog.Warn("restore ready; client will retry on schedule", "error", err)
		}
	}
	return nil
}

const partBytes = 512 << 10
const partsPerCommit = 8

// Write bounded groups of parts. The first group claims this request version,
// and each subsequent group verifies that the same upload is still active.
// Only the final commit exposes the manifest. A retry starts at part zero.
func (r relay) publishRestore(ctx context.Context, doc *firestore.DocumentSnapshot) error {
	var token [16]byte
	rand.Read(token[:])
	upload := hex.EncodeToString(token[:])
	digest := sha256.New()
	count := 0
	const capacity = partBytes * partsPerCommit
	buffer := make([]byte, 0, capacity)
	commit := func(final bool) error {
		return r.client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
			current, err := tx.Get(doc.Ref)
			if err != nil {
				return err
			}
			fields := current.Data()
			if fields["status"] != "requested" || count == 0 && !current.UpdateTime.Equal(doc.UpdateTime) ||
				count != 0 && fields["upload"] != upload {
				return errors.New("restore superseded")
			}
			n := count
			for start := 0; start < len(buffer); start += partBytes {
				part := doc.Ref.Collection("parts").Doc(strconv.Itoa(n))
				block := buffer[start:min(start+partBytes, len(buffer))]
				if err := tx.Set(part, map[string]any{"data": block}); err != nil {
					return err
				}
				n++
			}
			if final {
				return tx.Update(doc.Ref, []firestore.Update{
					{Path: "count", Value: n}, {Path: "sha256", Value: hex.EncodeToString(digest.Sum(nil))},
					{Path: "status", Value: "ready"}, {Path: "upload", Value: firestore.Delete},
					{Path: "issue", Value: firestore.Delete},
				})
			}
			if count == 0 {
				return tx.Update(doc.Ref, []firestore.Update{{Path: "upload", Value: upload}})
			}
			return nil
		})
	}
	version, _ := doc.Data()["version"].(int64)
	err := delivery.RestoreVersion(ctx, r.db, version, func(line []byte) error {
		digest.Write(line)
		for len(line) > 0 {
			if len(buffer) == capacity {
				if err := commit(false); err != nil {
					return err
				}
				count += partsPerCommit
				buffer = buffer[:0]
			}
			n := min(capacity-len(buffer), len(line))
			buffer = append(buffer, line[:n]...)
			line = line[n:]
		}
		return nil
	})
	if err != nil {
		return err
	}
	return commit(true)
}

// Deleting a parent document does not delete its subcollections. Remove all
// parts (including leftovers of interrupted uploads) before the marker.
func (r relay) clearRestore(ctx context.Context, doc *firestore.DocumentSnapshot) error {
	for {
		docs, err := doc.Ref.Collection("parts").Select().Limit(batchSize).Documents(ctx).GetAll()
		if err != nil {
			return err
		}
		if len(docs) == 0 {
			break
		}
		err = r.client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
			current, err := tx.Get(doc.Ref)
			if err != nil {
				return err
			}
			if !current.UpdateTime.Equal(doc.UpdateTime) {
				return errors.New("restore replaced during cleanup")
			}
			for _, part := range docs {
				if err := tx.Delete(part.Ref, firestore.LastUpdateTime(part.UpdateTime)); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	if doc.Data()["status"] == "expired" && doc.ReadTime.Before(doc.UpdateTime.Add(restoreTTL)) {
		return nil
	}
	_, err := doc.Ref.Delete(ctx, firestore.LastUpdateTime(doc.UpdateTime))
	return err
}
