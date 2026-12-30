package relay

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/iterator"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// V1 has no indexed ACK timestamp. Schedule a gradual sweep after the first
// retention period rather than reading the entire history on upgrade.
func (r relay) cleanupCursor(ctx context.Context, name string) (cleanup, error) {
	var c cleanup
	var due int64
	err := r.db.QueryRowContext(ctx, "SELECT cursor,due FROM relay_cleanup WHERE collection=?", name).Scan(&c.after, &due)
	if errors.Is(err, sql.ErrNoRows) {
		if name == "events" || name == "practices" {
			c.due = time.Now().Add(ackRetention)
		}
		return c, r.saveCleanup(ctx, name, c)
	}
	c.due = time.UnixMilli(due)
	return c, err
}

func (r relay) saveCleanup(ctx context.Context, name string, c cleanup) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO relay_cleanup(collection,cursor,due) VALUES(?,?,?)
        ON CONFLICT(collection) DO UPDATE SET cursor=excluded.cursor,due=excluded.due`, name, c.after, c.due.UnixMilli())
	return err
}

// Both -sync and the service respect the same page budget and persisted
// deadline. The in-memory cache keeps the 30-second idle path free of I/O.
func (r relay) maintain(ctx context.Context, cursors map[string]cleanup, now time.Time) error {
	var failures error
	for _, name := range []string{"events", "practices", uplinkCollection, "downlinkV2"} {
		c, ok := cursors[name]
		if !ok {
			var err error
			c, err = r.cleanupCursor(ctx, name)
			if err != nil {
				return err
			}
			cursors[name] = c
		}
		if now.Before(c.due) {
			continue
		}
		page := r.prunePage
		if name == uplinkCollection || name == "downlinkV2" {
			page = r.expireReceipts
		}
		next, err := page(ctx, name, now.Add(-ackRetention), c.after)
		if err != nil {
			failures = errors.Join(failures, fmt.Errorf("prune %s: %w", name, err))
		} else if next == "" {
			c.due = now.Add(24 * time.Hour)
		}
		c.after = next
		cursors[name] = c
		if err := r.saveCleanup(ctx, name, c); err != nil {
			return errors.Join(failures, err)
		}
	}
	return failures
}

// A V2 pending message never has ackedAt. Bound reads to expired receipt
// documents. Persist the tie-breaker too, since timestamps can be shared.
func (r relay) expireReceipts(ctx context.Context, name string, before time.Time, after string) (string, error) {
	q := r.user.Collection(name).Where("ackedAt", "<", before).OrderBy("ackedAt", firestore.Asc).OrderBy(firestore.DocumentID, firestore.Asc).Limit(batchSize)
	if after != "" {
		stamp, id, _ := strings.Cut(after, "/")
		at, err := time.Parse(time.RFC3339Nano, stamp)
		if err != nil {
			return after, err
		}
		q = q.StartAfter(at, id)
	}
	docs := q.Documents(ctx)
	defer docs.Stop()
	for range batchSize {
		doc, err := docs.Next()
		if err == iterator.Done {
			return "", nil
		}
		if err != nil {
			return after, err
		}
		fields := doc.Data()
		at, ok := fields["ackedAt"].(time.Time)
		if !ok {
			continue
		}
		digest, _ := fields["digest"].(string)
		if len(fields) == 4 && fields["acked"] == true && fields["version"] == int64(2) && len(digest) == 64 {
			_, err = doc.Ref.Delete(ctx, firestore.LastUpdateTime(doc.UpdateTime))
			if err != nil && status.Code(err) != codes.NotFound && status.Code(err) != codes.FailedPrecondition {
				return after, err
			}
		}
		after = at.UTC().Format(time.RFC3339Nano) + "/" + doc.Ref.ID
	}
	return after, nil
}
