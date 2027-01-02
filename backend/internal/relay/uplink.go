package relay

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"cloud.google.com/go/firestore"
	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const uplinkCollection = "uplinkV2"

// Publish capability once, leaving the switch to the phone after it drains
// its old outbox. Never reset the switch on restart or manual recovery.
func (r relay) advertise(ctx context.Context) error {
	ref := r.user.Collection("transport").Doc("current")
	_, err := ref.Get(ctx)
	if status.Code(err) == codes.NotFound {
		_, err = ref.Create(ctx, map[string]any{"version": 2, "active": false})
		if status.Code(err) == codes.AlreadyExists {
			return nil
		}
	}
	return err
}

type upstream struct {
	payload string
	digest  string
	count   int64
}

func readUpstream(fields map[string]any) (upstream, error) {
	msg := upstream{}
	if len(fields) != 4 || fields["version"] != int64(2) || fields["acked"] != false {
		return msg, delivery.ErrInvalidEvent
	}
	msg.digest, _ = fields["digest"].(string)
	if len(msg.digest) != 64 {
		return msg, delivery.ErrInvalidEvent
	}
	if s, ok := fields["payload"].(string); ok && s != "" {
		msg.payload = s
	} else if n, ok := fields["count"].(int64); ok && n >= 1 && n <= 8 {
		msg.count = n
	} else {
		return msg, delivery.ErrInvalidEvent
	}
	return msg, nil
}

func readUplinkPart(fields map[string]any, last bool) ([]byte, error) {
	data, _ := fields["data"].([]byte)
	if len(fields) != 1 || len(data) == 0 || len(data) > transferPartBytes || (!last && len(data) != transferPartBytes) {
		return nil, delivery.ErrInvalidEvent
	}
	return data, nil
}

// The phone writes all parts and the manifest atomically. The parent and
// every part are immutable until this receiver consumes them together.
func (r relay) receiveBatch(ctx context.Context, doc *firestore.DocumentSnapshot) error {
	msg, err := readUpstream(doc.Data())
	if err != nil {
		return err
	}
	var parts []*firestore.DocumentSnapshot
	if msg.count != 0 {
		refs := make([]*firestore.DocumentRef, msg.count)
		for i := range refs {
			refs[i] = doc.Ref.Collection("parts").Doc(strconv.Itoa(i))
		}
		parts, err = r.client.GetAll(ctx, refs)
		if err != nil {
			return err
		}
		var buf strings.Builder
		for i, part := range parts {
			data, err := readUplinkPart(part.Data(), i == len(parts)-1)
			if err != nil {
				return err
			}
			buf.Write(data)
		}
		msg.payload = buf.String()
		if !utf8.ValidString(msg.payload) {
			return delivery.ErrInvalidEvent
		}
	}

	// The storage boundary checks the digest, the message ID, every
	// reference, and the contiguous prefix, including on retries.
	if err := delivery.StoreBatch(ctx, r.db, doc.Ref.ID, msg.payload, msg.digest); err != nil {
		return err
	}
	ack, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	changes := []firestore.Update{
		{Path: "acked", Value: true}, {Path: "ackedAt", Value: firestore.ServerTimestamp},
	}
	guard := firestore.LastUpdateTime(doc.UpdateTime)
	if msg.count == 0 {
		_, err = doc.Ref.Update(ack, append(changes, firestore.Update{Path: "payload", Value: firestore.Delete}), guard)
		return err
	}
	return r.client.RunTransaction(ack, func(_ context.Context, tx *firestore.Transaction) error {
		for _, part := range parts {
			if err := tx.Delete(part.Ref, firestore.LastUpdateTime(part.UpdateTime)); err != nil {
				return err
			}
		}
		return tx.Update(doc.Ref, append(changes, firestore.Update{Path: "count", Value: firestore.Delete}), guard)
	})
}

// Firestore orders document IDs lexically (1, 10, 2). On a gap keep just
// the ID in memory. A predecessor unlocks its contiguous successors without
// a full query or waiting for an unrelated change to wake the listener.
func (r relay) batchReceiver() func(context.Context, *firestore.DocumentSnapshot) error {
	delayed := make(map[string]bool)
	return func(ctx context.Context, doc *firestore.DocumentSnapshot) error {
		for {
			id := doc.Ref.ID
			err := r.receiveBatch(ctx, doc)
			if errors.Is(err, delivery.ErrBatchGap) {
				delayed[id] = true
				return nil
			}
			if err != nil {
				return err
			}
			delete(delayed, id)
			if len(delayed) == 0 {
				return nil
			}
			stream, suffix, _ := strings.Cut(id, "-")
			n, _ := strconv.ParseInt(suffix, 10, 64) // Already validated by StoreBatch.
			next := stream + "-" + strconv.FormatInt(n+1, 10)
			if !delayed[next] {
				return nil
			}
			doc, err = doc.Ref.Parent.Doc(next).Get(ctx)
			if err != nil {
				return err
			}
		}
	}
}
