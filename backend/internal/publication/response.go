package publication

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/metrics"
)

type responseSample struct {
	Role     string `json:"role"`
	Result   string `json:"result"`
	Duration int64  `json:"durationMs"`
}

// Request times the complete adapter call, before content validation. Losing a
// sample must never turn a paid response into a retry.
func Request(ctx context.Context, db *sql.DB, lang, runID, role, prompt string, generate func(context.Context, string) (string, error)) (string, error) {
	started := time.Now()
	raw, err := generate(ctx, prompt)
	sample := responseSample{role, "success", time.Since(started).Milliseconds()}
	switch {
	case errors.Is(err, context.DeadlineExceeded) || (err != nil && ctx.Err() == context.DeadlineExceeded):
		sample.Result = "timeout"
	case errors.Is(err, context.Canceled):
		return raw, err
	case err != nil:
		sample.Result = "error"
	}
	metrics.Response(ctx, lang, role, sample.Result, started, sample.Duration)
	data, _ := json.Marshal(sample)
	// A caller deadline can itself be the outcome. Bound the independent write.
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	if err := appendStage(writeCtx, db, lang, runID, "acp_response", string(data)); err != nil {
		slog.Warn("could not record ACP response time")
	}
	return raw, err
}

type ResponseStats struct {
	SuccessRatePct float64 `json:"successRatePct"`
	TimeoutRatePct float64 `json:"timeoutRatePct"`
	Calls          int     `json:"calls"`
	Successes      int     `json:"successes"`
	Errors         int     `json:"errors"`
	Timeouts       int     `json:"timeouts"`
	P50            *int64  `json:"p50Ms"`
	P95            *int64  `json:"p95Ms"`
}

func withResponses(ctx context.Context, db *sql.DB, lang string, stats []StageStat) ([]StageStat, error) {
	rows, err := db.QueryContext(ctx, "SELECT payload FROM generation_history WHERE lang=? AND stage='acp_response'", lang)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	durations := map[string][]int64{}
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var sample responseSample
		if err := json.Unmarshal(data, &sample); err != nil {
			return nil, err
		}
		i := slices.IndexFunc(stats, func(s StageStat) bool { return s.Stage == sample.Role })
		if i < 0 {
			i = len(stats)
			stats = append(stats, StageStat{Stage: sample.Role})
		}
		if stats[i].Response == nil {
			stats[i].Response = &ResponseStats{}
		}
		r := stats[i].Response
		r.Calls++
		switch sample.Result {
		case "success":
			r.Successes++
			durations[sample.Role] = append(durations[sample.Role], sample.Duration)
		case "timeout":
			r.Timeouts++
		case "error":
			r.Errors++
		}
	}
	for _, s := range stats {
		r := s.Response
		if r == nil {
			continue
		}
		r.SuccessRatePct = 100 * float64(r.Successes) / float64(r.Calls)
		r.TimeoutRatePct = 100 * float64(r.Timeouts) / float64(r.Calls)
		d := durations[s.Stage]
		if len(d) > 0 {
			slices.Sort(d)
			r.P50 = &d[(len(d)-1)/2]
			r.P95 = &d[(95*len(d)-1)/100]
		}
	}
	return stats, rows.Err()
}
