package publication

import (
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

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
