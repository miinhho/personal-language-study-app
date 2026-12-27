package publication

import (
	"errors"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestChargeReviewCommitsBudgetAndAttemptTogether(t *testing.T) {
	ctx, db := t.Context(), openDailyStore(t)
	const day = "2027-01-03"
	const draft = `{"day":"2027-01-03","slot":0,"calls":0}`
	const first = `{"day":"2027-01-03","slot":0,"calls":1}`
	const second = `{"day":"2027-01-03","slot":0,"calls":2}`
	if err := AcquireGeneration(ctx, db, "en", "worker"); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceReview(ctx, db, "en", "worker", "", draft); err != nil {
		t.Fatal(err)
	}
	check := func(want string, calls int) {
		t.Helper()
		if got, err := PendingReview(ctx, db, "en"); err != nil || got != want {
			t.Fatal("unexpected checkpoint", got, err)
		}
		if got, err := DailyCallsForDay(ctx, db, "en", day); err != nil || got != calls {
			t.Fatal("unexpected charge", got, err)
		}
	}
	if err := ChargeReview(ctx, db, "en", day, "worker", draft, first, 0); !errors.Is(err, ErrDailyCalls) {
		t.Fatal("reserved despite no available budget", err)
	}
	check(draft, 0)
	if err := ChargeReview(ctx, db, "en", day, "worker", draft, first, 1); err != nil {
		t.Fatal(err)
	}
	check(first, 1)
	if err := ChargeReview(ctx, db, "en", day, "worker", draft, second, 2); err == nil {
		t.Fatal("stale checkpoint spent a call")
	}
	check(first, 1)
	if err := ChargeReview(ctx, db, "en", day, "worker", first, second, 1); !errors.Is(err, ErrDailyCalls) {
		t.Fatal("daily limit did not roll back the attempt", err)
	}
	check(first, 1)
	if err := ChargeReview(ctx, db, "en", "2027-01-04", "worker", first, second, 2); err == nil {
		t.Fatal("used another day's budget")
	}
	check(first, 1)
}

func reviewPractice(id, reply string) wire.Practice {
	return wire.Practice{ID: id, Lang: "en", Title: "기차", Situation: "역", Category: "여행·이동", CreatedAt: 1, Lines: []wire.Line{
		{Text: "Hurry up.", Translation: "서둘러.", Uses: []wire.Usage{{Start: 0, End: 5, Surface: "Hurry", Lemma: "hurry", Sense: "rush", Meaning: "서두르다"}}},
		{Mine: true, Text: reply, Translation: "그래.", Uses: []wire.Usage{}},
	}}
}

func TestCheckpointRequiresExactPreviousPayloadAndLiveLease(t *testing.T) {
	ctx, db := t.Context(), openDailyStore(t)
	const draft = `{"ID":"a","day":"2027-01-03","slot":0}`
	const edit = `{"ID":"a","day":"2027-01-03","slot":0,"Feedback":"clarify"}`
	if err := ReplaceReview(ctx, db, "en", "worker", "", draft); err == nil {
		t.Fatal("staged without lease")
	}
	if err := AcquireGeneration(ctx, db, "en", "worker"); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceReview(ctx, db, "en", "other", "", draft); err == nil {
		t.Fatal("staged with wrong owner")
	}
	if err := ReplaceReview(ctx, db, "en", "worker", "", draft); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ previous, next string }{{"", edit}, {draft + " ", edit}, {draft, "invalid"}} {
		if err := ReplaceReview(ctx, db, "en", "worker", tc.previous, tc.next); err == nil {
			t.Fatal("accepted inconsistent update", tc)
		}
		if got, err := PendingReview(ctx, db, "en"); err != nil || got != draft {
			t.Fatal("lost staged draft", got, err)
		}
	}
	if err := ReplaceReview(ctx, db, "en", "worker", draft, edit); err != nil {
		t.Fatal(err)
	}
	if got, err := PendingReview(ctx, db, "en"); err != nil || got != edit {
		t.Fatal("edit not checkpointed", got, err)
	}
}
