package database

import (
	"path/filepath"
	"testing"
	"time"
)

func TestRefillLeaseCoversGenerationAndReview(t *testing.T) {
	ctx := t.Context()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "study.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	before := time.Now()
	needed, err := ReserveGeneration(ctx, db, "en", "owner", 1)
	after := time.Now()
	if err != nil || !needed {
		t.Fatalf("reserve=%t: %v", needed, err)
	}
	var expires int64
	if err := db.QueryRowContext(ctx, "SELECT expires_at FROM refill_leases WHERE lang='en'").Scan(&expires); err != nil {
		t.Fatal(err)
	}
	if expires < before.Add(24*time.Minute).UnixMilli() || expires > after.Add(refillLeaseDuration).UnixMilli() {
		t.Fatalf("lease expiry %v does not cover all eight adapter turns", time.UnixMilli(expires))
	}
	if _, err := ReserveGeneration(ctx, db, "en", "other", 1); err == nil {
		t.Fatal("live lease was replaced")
	}
	if err := ReleaseGeneration(ctx, db, "en", "other"); err != nil {
		t.Fatal(err)
	}
	var owner string
	if err := db.QueryRowContext(ctx, "SELECT owner FROM refill_leases WHERE lang='en'").Scan(&owner); err != nil || owner != "owner" {
		t.Fatalf("lease owner=%q: %v", owner, err)
	}
	if err := ReleaseGeneration(ctx, db, "en", "owner"); err != nil {
		t.Fatal(err)
	}
}
