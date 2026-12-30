package relay

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
)

// An explicit Sync ignores backoff. In an automatic pass, each attempted
// delivery moves beyond a fixed cutoff so one broken record cannot monopolize it.
func (r relay) send(ctx context.Context, manual bool) error {
	var last string
	firstFailure := r.finishDownlinkDeletes(ctx)
	// Only a new publication needs capability negotiation, once per pass.
	active := sync.OnceValues(func() (bool, error) { return r.downlinkActive(ctx) })
	var published bool
	cutoff := time.Now()
	for n := 0; manual || n < batchSize; n++ {
		var p *delivery.PendingPractice
		var err error
		if manual {
			p, err = delivery.NextPendingPractice(ctx, r.db, last)
		} else {
			p, err = delivery.NextDuePractice(ctx, r.db, cutoff)
		}
		if err != nil {
			return err
		}
		if p == nil {
			break
		}
		last = p.ID
		expected, sendErr := practiceEnvelope(p.ID, p.Payload)
		state := waiting
		legacyConfirmed := false
		delay := 30 * time.Second << min(p.Attempts, 6)
		if sendErr == nil {
			id, fresh, err := r.routePractice(ctx, p, active)
			if errors.Is(err, sql.ErrNoRows) {
				continue // The ACK watcher confirmed this row in the meantime.
			}
			if err != nil && id == "" {
				// Don't advance attempts until a route has been selected.
				return errors.Join(firstFailure, err)
			}
			call, cancel := context.WithTimeout(ctx, 15*time.Second)
			switch {
			case err != nil:
				sendErr = err
			case id == "":
				state, sendErr = r.publishLegacy(call, p.ID, expected)
				legacyConfirmed = sendErr == nil && state == confirmed
			default:
				state, sendErr = r.publishDownlink(call, id, p.ID, expected, fresh)
				if sendErr == nil {
					// The live ACK watcher handles normal delivery. Only
					// reconcile a missing response after its retention window.
					delay = ackRetention
				}
			}
			cancel()
		}
		if sendErr != nil {
			if firstFailure == nil {
				firstFailure = fmt.Errorf("publish %s: %w", p.ID, sendErr)
			}
		} else if state == created {
			published = true
		}
		now := time.Now()
		// Only confirmDownlink may acknowledge V2, using the delivery ID.
		if err := delivery.RecordAttempt(ctx, r.db, p.ID, now, now.Add(delay), legacyConfirmed); err != nil {
			return err
		}
	}
	if published && r.notifyProject != "" {
		if _, err := SendHint(ctx, r.notifyProject); err != nil {
			slog.Warn("FCM hint failed; client will retry on schedule", "error", err)
		} else {
			slog.Info("FCM accepted sync hint")
		}
	}
	return firstFailure
}
