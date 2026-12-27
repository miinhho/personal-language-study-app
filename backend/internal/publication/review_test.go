package publication

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func reviewPractice(id, reply string) wire.Practice {
	return wire.Practice{ID: id, Lang: "en", Title: "기차", Situation: "역", Category: "여행·이동", CreatedAt: 1, Lines: []wire.Line{
		{Text: "Hurry up.", Translation: "서둘러.", Uses: []wire.Usage{{Start: 0, End: 5, Surface: "Hurry", Lemma: "hurry", Sense: "rush", Meaning: "서두르다"}}},
		{Mine: true, Text: reply, Translation: "그래.", Uses: []wire.Usage{}},
	}}
}

func TestPendingReviewAtomicCompletion(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	checkPending := func(want string) {
		t.Helper()
		if got, err := PendingReview(ctx, db, "en"); err != nil || got != want {
			t.Fatalf("pending %q, want %q: %v", got, want, err)
		}
	}
	count := func(table string, want int) {
		t.Helper()
		var got int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&got); err != nil || got != want {
			t.Fatalf("%s: %d, want %d: %v", table, got, want, err)
		}
	}
	reserve := func(owner string) {
		t.Helper()
		if ok, err := ReserveGeneration(ctx, db, "en", owner, 3); err != nil || !ok {
			t.Fatalf("reserve: %v %v", ok, err)
		}
	}
	const payload = `{"drafts":[1,2,3]}`
	checkPending("")
	if err := StageReview(ctx, db, "en", "owner", payload); err == nil {
		t.Fatal("staged without a lease")
	}
	reserve("owner")
	if err := StageReview(ctx, db, "en", "other", payload); err == nil {
		t.Fatal("staged with wrong owner")
	}
	if err := StageReview(ctx, db, "en", "owner", "invalid"); err == nil {
		t.Fatal("staged invalid JSON")
	}
	if err := StageReview(ctx, db, "en", "owner", payload); err != nil {
		t.Fatal(err)
	}
	if err := StageReview(ctx, db, "en", "owner", `{"other":true}`); err == nil {
		t.Fatal("overwrote pending review")
	}
	checkPending(payload)
	if _, err := FinishReview(ctx, db, "en", "other", payload, nil, 3); err == nil {
		t.Fatal("finished with wrong owner")
	}
	if _, err := FinishReview(ctx, db, "en", "owner", `{"drafts":[1,2,3]} `, nil, 3); err == nil {
		t.Fatal("finished with a different payload")
	}
	first, second := reviewPractice("a", "OK."), reviewPractice("b", "Certainly.")
	invalid := second
	invalid.Title = ""
	if _, err := FinishReview(ctx, db, "en", "owner", payload, []wire.Practice{first, invalid}, 3); err == nil {
		t.Fatal("finished invalid batch")
	}
	checkPending(payload)
	count("practices", 0)
	count("outbox", 0)
	count("refill_leases", 1)
	// A smaller current target must cap publication even after a long review.
	n, err := FinishReview(ctx, db, "en", "owner", payload, []wire.Practice{first, second}, 1)
	if err != nil || n != 1 {
		t.Fatalf("finish: %d %v", n, err)
	}
	checkPending("")
	count("practices", 1)
	count("outbox", 1)
	count("refill_leases", 0)
	if _, err := FinishReview(ctx, db, "en", "owner", payload, nil, 3); err == nil {
		t.Fatal("finished twice")
	}
	reserve("next")
	if err := StageReview(ctx, db, "en", "next", `[]`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE refill_leases SET expires_at=? WHERE lang='en'", time.Now().Add(-time.Second).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if _, err := FinishReview(ctx, db, "en", "next", `[]`, nil, 3); err == nil {
		t.Fatal("finished expired lease")
	}
	checkPending(`[]`)
	reserve("resumed")
	if n, err := FinishReview(ctx, db, "en", "resumed", `[]`, nil, 3); err != nil || n != 0 {
		t.Fatalf("reject all: %d %v", n, err)
	}
	checkPending("")
	count("refill_leases", 0)
}
