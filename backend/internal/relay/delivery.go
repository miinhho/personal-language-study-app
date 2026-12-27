package relay

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type envelope struct {
	Version int    `firestore:"version"`
	Payload string `firestore:"payload"`
	Acked   bool   `firestore:"acked"`
}

// DataTo coerces 1.0 to an integer and defaults a missing acked to false.
// Match the mobile reader's field types before accepting or pruning a document.
func readEnvelope(fields map[string]any) (envelope, bool) {
	payload, _ := fields["payload"].(string)
	acked, ok := fields["acked"].(bool)
	if len(fields) != 3 || fields["version"] != int64(wire.Version) || payload == "" || !ok {
		return envelope{}, false
	}
	return envelope{Version: wire.Version, Payload: payload, Acked: acked}, true
}

func (r relay) receive(ctx context.Context, doc *firestore.DocumentSnapshot) error {
	msg, ok := readEnvelope(doc.Data())
	if !ok || msg.Acked {
		return fmt.Errorf("%w: invalid envelope", delivery.ErrInvalidEvent)
	}
	if err := delivery.StoreEvent(ctx, r.db, doc.Ref.ID, msg.Payload); err != nil {
		return err
	}

	// A crash here leaves an unacknowledged event. The same ID and bytes
	// can be replayed safely, including after a failed ACK response.
	ack, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	_, err := doc.Ref.Update(ack, []firestore.Update{{Path: "acked", Value: true}}, firestore.LastUpdateTime(doc.UpdateTime))
	return err
}

type deliveryState int

const (
	waiting deliveryState = iota
	created
	confirmed
)

func validatePractice(id, payload string) error {
	var p wire.Practice
	if json.Unmarshal([]byte(payload), &p, json.RejectUnknownMembers(true)) != nil || p.ID != id || p.Validate() != nil {
		return errors.New("invalid practice in outbox")
	}
	return nil
}

func (r relay) publish(ctx context.Context, id, payload string) (deliveryState, error) {
	// Keep time for the parent to persist backoff even when an RPC stalls.
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := validatePractice(id, payload); err != nil {
		return waiting, err
	}
	ref := r.user.Collection("practices").Doc(id)
	doc, err := ref.Get(ctx)
	if status.Code(err) == codes.NotFound {
		// Create never resets a concurrent ACK. A concurrent creation will
		// be reconciled on the next attempt.
		_, err := ref.Create(ctx, envelope{Version: wire.Version, Payload: payload})
		return created, err
	}
	if err != nil {
		return waiting, err
	}
	msg, ok := readEnvelope(doc.Data())
	if !ok {
		return waiting, errors.New("invalid practice envelope")
	}
	if msg.Payload != payload {
		return waiting, errors.New("practice ID reused with different content")
	}
	if msg.Acked {
		return confirmed, nil
	}
	return waiting, nil
}
