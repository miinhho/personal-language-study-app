package publication

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

func TestLeaseCoversTurnUntilNextCheckpoint(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := AcquireGeneration(ctx, db, "en", ""); err == nil {
		t.Fatal("accepted empty generation owner")
	}
	before := time.Now()
	err = AcquireGeneration(ctx, db, "en", "owner")
	after := time.Now()
	if err != nil {
		t.Fatal(err)
	}
	var expires int64
	if err := db.QueryRowContext(ctx, "SELECT expires_at FROM refill_leases WHERE lang='en'").Scan(&expires); err != nil {
		t.Fatal(err)
	}
	if expires < before.Add(8*time.Minute).UnixMilli() || expires > after.Add(8*time.Minute).UnixMilli() {
		t.Fatalf("lease expiry %v does not match the checkpoint window", time.UnixMilli(expires))
	}
	if err := AcquireGeneration(ctx, db, "en", "other"); err == nil {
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
