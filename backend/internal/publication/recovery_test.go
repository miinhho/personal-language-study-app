package publication

import (
	"errors"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestRecoveryDoesNotReopenLaterSnapshotPlansOrUseIneligibleSettings(t *testing.T) {
	ctx, db := t.Context(), openDailyStore(t)
	defaults := wire.Generation{Daily: 3, UnreadLimit: 21}
	if _, err := ResumeGeneration(ctx, db, "2027-01-01", defaults, defaults); err == nil {
		t.Fatal("resume changed a non-restored database")
	}
	if _, err := db.Exec(`INSERT INTO generation_recovery(singleton) VALUES(1);
		INSERT INTO daily_plans(lang,day,daily,unread_limit,assignments)
		VALUES('ja','2027-01-03',3,21,'["{}"]')`); err != nil {
		t.Fatal(err)
	}
	policyEvent(t, db, "future", "2027-01-02", 11, 0, 9)
	after, err := ResumeGeneration(ctx, db, "2027-01-01", wire.Generation{Daily: 0, UnreadLimit: 9}, defaults)
	if err != nil || after != "2027-01-03" {
		t.Fatal(after, err)
	}
	if err := GenerationReady(ctx, db, "2027-01-03"); !errors.Is(err, ErrDeferred) {
		t.Fatal(err)
	}
	if err := GenerationReady(ctx, db, "2027-01-04"); err != nil {
		t.Fatal(err)
	}
}
