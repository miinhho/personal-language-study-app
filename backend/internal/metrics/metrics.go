// Package metrics reports opt-in PC generation telemetry. No durable queue:
// a missing sample is preferable to blocking publication or replaying content.
package metrics

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type key struct{}
type event struct {
	Name  string         `json:"event"`
	At    time.Time      `json:"timestamp"`
	Props map[string]any `json:"properties"`
}
type sink chan event

func Start(ctx context.Context) (context.Context, func()) {
	exe, err := os.Executable()
	if err != nil {
		return ctx, func() {}
	}
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "posthog.token"))
	token := strings.TrimSpace(string(raw))
	if err != nil || !strings.HasPrefix(token, "phc_") {
		return ctx, func() {}
	}
	client := &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return WithClient(ctx, token, client)
}

func WithClient(ctx context.Context, token string, client *http.Client) (context.Context, func()) {
	q := make(sink, 64)
	done := make(chan struct{})
	sendCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	go func() {
		defer close(done)
		for e := range q {
			if sendCtx.Err() != nil {
				return
			}
			data, _ := json.Marshal(map[string]any{"api_key": token, "batch": []event{e}})
			req, _ := http.NewRequestWithContext(sendCtx, http.MethodPost, "https://us.i.posthog.com/batch/", bytes.NewReader(data))
			req.Header.Set("Content-Type", "application/json")
			res, err := client.Do(req)
			if err == nil {
				_, _ = io.Copy(io.Discard, res.Body)
				res.Body.Close()
				if res.StatusCode/100 == 2 {
					continue
				}
			}
			slog.Warn("PC metrics delivery failed")
		}
	}()
	return context.WithValue(ctx, key{}, q), func() {
		close(q)
		select {
		case <-done:
		case <-time.After(4 * time.Second):
		}
		cancel()
		<-done
	}
}

func emit(ctx context.Context, name, lang string, at time.Time, p map[string]any) {
	q, _ := ctx.Value(key{}).(sink)
	if q == nil || (lang != "en" && lang != "ja") {
		return
	}
	p["distinct_id"] = "study-pc"
	p["$process_person_profile"] = false
	p["$geoip_disable"] = true
	p["product"] = "study_pc"
	p["language"] = lang
	select {
	case q <- event{name, at, p}:
	default:
	}
}

type traceKey struct{}
type Trace struct {
	id                  string
	started             time.Time
	Published, Rejected bool
	Invalid             int
}

func Begin(ctx context.Context) (context.Context, *Trace) {
	t := &Trace{started: time.Now()}
	if ctx.Value(key{}) != nil {
		t.id = rand.Text()
	}
	return context.WithValue(ctx, traceKey{}, t), t
}

func (t *Trace) Finish(ctx context.Context, lang string, failed bool) {
	outcome := "discarded"
	switch {
	case failed:
		outcome = "interrupted"
	case t.Published:
		outcome = "published"
	case t.Rejected:
		outcome = "rejected"
	}
	emit(ctx, "$ai_trace", lang, t.started, map[string]any{
		"$ai_trace_id":      t.id,
		"$ai_span_name":     "practice",
		"$ai_latency":       time.Since(t.started).Seconds(),
		"$ai_is_error":      failed,
		"outcome":           outcome,
		"invalid_responses": t.Invalid,
	})
}

func Response(ctx context.Context, lang, role, result string, at time.Time, ms int64) {
	t, _ := ctx.Value(traceKey{}).(*Trace)
	if t == nil || t.id == "" || (role != "producer" && role != "reviewer") {
		return
	}
	emit(ctx, "$ai_span", lang, at, map[string]any{
		"$ai_trace_id":  t.id,
		"$ai_span_id":   rand.Text(),
		"$ai_span_name": role,
		"$ai_latency":   float64(ms) / 1000,
		"$ai_is_error":  result != "success",
		"result":        result,
		"duration_ms":   ms,
	})
}

func Enabled(ctx context.Context) bool { return ctx.Value(key{}) != nil }

func Day(ctx context.Context, lang, day string, target, published, calls, limit int, status string) {
	emit(ctx, "practice_generation_day", lang, time.Now(), map[string]any{"plan_day": day, "target": target, "published": published, "calls": calls, "call_limit": limit, "status": status})
}
