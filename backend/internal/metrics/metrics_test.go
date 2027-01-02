package metrics

import (
	"context"
	"testing"
	"time"
)

func TestTraceContainsOnlyOperationalProperties(t *testing.T) {
	q := make(sink, 2)
	ctx := context.WithValue(t.Context(), key{}, q)
	run, trace := Begin(ctx)
	Response(run, "en", "private", "success", time.Now(), 1)
	Response(run, "en", "reviewer", "timeout", time.Now(), 1250)
	trace.Finish(ctx, "en", true)
	if len(q) != 2 {
		t.Fatalf("events=%d", len(q))
	}
	// Dropping a sample on overflow must not hold up generation.
	Day(ctx, "ja", "2027-01-03", 3, 1, 5, 9, "incomplete")
	span, attempt := <-q, <-q
	if span.Name != "$ai_span" || span.Props["$ai_latency"] != 1.25 || span.Props["$ai_is_error"] != true || attempt.Props["outcome"] != "interrupted" || span.Props["$ai_trace_id"] != attempt.Props["$ai_trace_id"] || trace.id == "" {
		t.Fatal("missing timeout or trace correlation")
	}
	for _, e := range []event{span, attempt} {
		for k := range e.Props {
			switch k {
			case "distinct_id", "$process_person_profile", "$geoip_disable", "product", "language", "$ai_trace_id", "$ai_span_id", "$ai_span_name", "$ai_latency", "$ai_is_error", "outcome", "invalid_responses", "result", "duration_ms":
			default:
				t.Fatalf("unexpected property %s", k)
			}
		}
	}
}
