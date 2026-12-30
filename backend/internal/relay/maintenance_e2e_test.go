//go:build e2e

package relay

import (
	"context"
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	pb "cloud.google.com/go/firestore/apiv1/firestorepb"
	"google.golang.org/api/option"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/stats"
)

// Observe actual documents returned by the emulator, not query invocations
// or estimates of billed reads (empty queries carry a separate minimum).
type maintenanceReads struct{ count atomic.Int64 }

func (*maintenanceReads) TagRPC(ctx context.Context, _ *stats.RPCTagInfo) context.Context {
	return metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer owner")
}
func (*maintenanceReads) TagConn(ctx context.Context, _ *stats.ConnTagInfo) context.Context {
	return ctx
}
func (*maintenanceReads) HandleConn(context.Context, stats.ConnStats) {}
func (m *maintenanceReads) HandleRPC(_ context.Context, s stats.RPCStats) {
	if p, ok := s.(*stats.InPayload); ok {
		if res, ok := p.Payload.(*pb.RunQueryResponse); ok && res.GetDocument() != nil {
			m.count.Add(1)
		}
	}
}

func testMaintenance(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	var reads maintenanceReads
	// TestEmulator requires this exact loopback endpoint and the demo project.
	conn, err := grpc.NewClient("passthrough:///127.0.0.1:8080", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(&reads))
	check(t, err)
	defer conn.Close()
	client, err := firestore.NewClient(ctx, project, option.WithGRPCConn(conn))
	check(t, err)
	defer client.Close()
	n := 128
	if os.Getenv("STUDY_MEASURE_RELAY") == "1" {
		n = 10000
	}
	for _, size := range []int{0, n} {
		r := relay{db: testDB(t), client: client, user: client.Collection("users").Doc(fmt.Sprintf("idle-%d", time.Now().UnixNano()))}
		collection := r.user.Collection("events")
		for start := 0; start < size; start += 400 {
			check(t, client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
				for i := start; i < min(start+400, size); i++ {
					if err := tx.Create(collection.Doc(fmt.Sprint(i)), envelope{Version: 1, Acked: true, Payload: "{}"}); err != nil {
						return err
					}
				}
				return nil
			}))
		}
		now := time.Now()
		reads.count.Store(0)
		check(t, r.prune(ctx, now.Add(-ackRetention)))
		baseline := reads.count.Swap(0)
		cursors := map[string]cleanup{}
		for elapsed := time.Duration(0); elapsed <= 24*time.Hour; elapsed += 30 * time.Second {
			if elapsed == 12*time.Hour {
				cursors = map[string]cleanup{}
			}
			check(t, r.maintain(ctx, cursors, now.Add(elapsed)))
		}
		got := reads.count.Load()
		t.Logf("cleanup documents returned: history=%d, legacy startup=%d, new startup + restart + 24h simulated idle=%d", size, baseline, got)
		if baseline != int64(size) || got != 0 {
			t.Fatal("unexpected maintenance traffic")
		}
	}
}
