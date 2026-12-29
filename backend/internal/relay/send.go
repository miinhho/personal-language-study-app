package relay

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
)

// An explicit Sync ignores backoff. In an automatic pass, each attempted
// delivery moves beyond a fixed cutoff so one broken record cannot monopolize it.
func (r relay) send(ctx context.Context, manual bool) error {
	var last string
	var firstFailure error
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
		state, sendErr := r.publish(ctx, p.ID, p.Payload)
		if sendErr != nil {
			if firstFailure == nil {
				firstFailure = fmt.Errorf("publish %s: %w", p.ID, sendErr)
			}
		} else if state == created {
			published = true
		}
		now := time.Now()
		delay := 30 * time.Second << min(p.Attempts, 6)
		if err := delivery.RecordAttempt(ctx, r.db, p.ID, now, now.Add(delay), state == confirmed); err != nil {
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
