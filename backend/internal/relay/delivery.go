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
func readEnvelope(fields map[string]any, version int) (envelope, bool) {
	payload, _ := fields["payload"].(string)
	acked, ok := fields["acked"].(bool)
	if len(fields) != 3 || fields["version"] != int64(version) || payload == "" || !ok {
		return envelope{}, false
	}
	return envelope{Version: version, Payload: payload, Acked: acked}, true
}

func (r relay) receive(ctx context.Context, doc *firestore.DocumentSnapshot) error {
	msg, ok := readEnvelope(doc.Data(), wire.Version)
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

func practiceEnvelope(id, payload string) (envelope, error) {
	var p wire.Practice
	if json.Unmarshal([]byte(payload), &p, json.RejectUnknownMembers(true)) != nil || p.ID != id || p.Validate() != nil {
		return envelope{}, errors.New("invalid practice payload or document ID")
	}
	return envelope{Version: p.Version(), Payload: payload}, nil
}

// Pruning has no outgoing message to compare against. Derive the expected
// version from the payload before checking for an identical local record.
func readACK(collection, id string, fields map[string]any) (envelope, bool) {
	version := wire.Version
	if collection == "practices" {
		payload, _ := fields["payload"].(string)
		expected, err := practiceEnvelope(id, payload)
		if err != nil {
			return envelope{}, false
		}
		version = expected.Version
	}
	msg, ok := readEnvelope(fields, version)
	return msg, ok && msg.Acked
}

func (r relay) publish(ctx context.Context, id, payload string) (deliveryState, error) {
	// Keep time for the parent to persist backoff even when an RPC stalls.
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	expected, err := practiceEnvelope(id, payload)
	if err != nil {
		return waiting, err
	}
	ref := r.user.Collection("practices").Doc(id)
	doc, err := ref.Get(ctx)
	if status.Code(err) == codes.NotFound {
		// Create never resets a concurrent ACK. A concurrent creation will
		// be reconciled on the next attempt.
		_, err := ref.Create(ctx, expected)
		return created, err
	}
	if err != nil {
		return waiting, err
	}
	msg, ok := readEnvelope(doc.Data(), expected.Version)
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
