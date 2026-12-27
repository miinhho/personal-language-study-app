package publication

import (
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestPracticePayloadByteLimit(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	data, err := os.ReadFile("../../../contracts/practice.json")
	if err != nil {
		t.Fatal(err)
	}
	var p wire.Practice
	if err := json.Unmarshal(data, &p); err != nil {
		t.Fatal(err)
	}
	p.Title += " <A & B>"
	base, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	padding := maxPracticeBytes - len(base)
	p.Title += strings.Repeat("역", padding/3) + strings.Repeat("!", padding%3)
	oversized := p
	oversized.Title += "!"
	if err := Save(ctx, db, oversized); err == nil {
		t.Fatal("accepted oversized transfer")
	}
	if count, err := learner.Unread(ctx, db, p.Lang); err != nil || count != 0 {
		t.Fatalf("undeliverable practice counted as stock: %d, %v", count, err)
	}
	if err := Save(ctx, db, p); err != nil {
		t.Fatal(err)
	}
	var payload string
	if err := db.QueryRow("SELECT payload FROM outbox WHERE id=?", p.ID).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if len(payload) != maxPracticeBytes || !strings.Contains(payload, "<A & B>") {
		t.Fatalf("unexpected outbox encoding (%d bytes)", len(payload))
	}
}

func TestAtomicPublicationAndUnread(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p := wire.Practice{ID: "a", Lang: "en", Title: "기차", Situation: "역", Category: "여행·이동", CreatedAt: 1, Lines: []wire.Line{
		{Text: "Hurry up.", Translation: "서둘러.", Uses: []wire.Usage{{Start: 0, End: 5, Surface: "Hurry", Lemma: "hurry", Sense: "rush", Meaning: "서두르다"}}},
		{Mine: true, Text: "OK.", Translation: "그래.", Uses: []wire.Usage{}},
	}}
	exec := func(query string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	count := func(n int) {
		t.Helper()
		if got, err := learner.Unread(ctx, db, "en"); err != nil || got != n {
			t.Fatalf("unread=%d want %d, %v", got, n, err)
		}
	}
	exec("CREATE TRIGGER reject BEFORE INSERT ON outbox BEGIN SELECT RAISE(ABORT,'full'); END")
	if err := Save(ctx, db, p); err == nil {
		t.Fatal("outbox write failure ignored")
	}
	count(0)
	exec("DROP TRIGGER reject")
	if err := Save(ctx, db, p); err != nil {
		t.Fatal(err)
	}
	h, err := learner.ExposureHistory(ctx, db, "en")
	if err != nil || len(h.RecentByCategory[p.Category]) != 1 || h.RecentByCategory[p.Category][0] != p.Situation {
		t.Fatalf("missing scene for editorial review: %v, %v", h, err)
	}
	p.ID = "b"
	if err := Save(ctx, db, p); !errors.Is(err, ErrDuplicatePractice) {
		t.Fatalf("duplicate returned %v", err)
	}
	exec(`UPDATE outbox SET acked_at=41;
    INSERT INTO events VALUES('b','{"kind":"bookmark","lang":"en","practiceId":"a"}',45)`)
	count(1)
	exec(`INSERT INTO events VALUES('o','{"kind":"open","lang":"en","practiceId":"a"}',46)`)
	count(0)
}

func TestSaveGeneratedBatchValidationAndStock(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	base := wire.Practice{ID: "a", Lang: "en", Title: "기차", Situation: "역", Category: "여행·이동", CreatedAt: 1, Lines: []wire.Line{
		{Text: "Hurry up.", Translation: "서둘러.", Uses: []wire.Usage{{Start: 0, End: 5, Surface: "Hurry", Lemma: "hurry", Sense: "rush", Meaning: "서두르다"}}},
		{Mine: true, Text: "OK.", Translation: "그래.", Uses: []wire.Usage{}},
	}}
	second := base
	second.ID = "b"
	second.Lines = append([]wire.Line(nil), base.Lines...)
	second.Lines[1].Text = "Certainly."
	third := base
	third.ID = "c"
	third.Lines = append([]wire.Line(nil), base.Lines...)
	third.Lines[1].Text = "Of course."
	reserve := func(owner string, target int) {
		t.Helper()
		ok, err := ReserveGeneration(ctx, db, "en", owner, target)
		if err != nil || !ok {
			t.Fatalf("reserve: %v, %v", ok, err)
		}
	}
	count := func(table string, want int) {
		t.Helper()
		var got int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&got); err != nil || got != want {
			t.Fatalf("%s count = %d, want %d, error %v", table, got, want, err)
		}
	}
	reserve("owner", 2)
	if _, err := SaveUniqueGeneratedBatch(ctx, db, nil, "owner", 2); err == nil {
		t.Fatal("accepted empty batch")
	}
	mixed := second
	mixed.Lang = "ja"
	if _, err := SaveUniqueGeneratedBatch(ctx, db, []wire.Practice{base, mixed}, "owner", 2); err == nil {
		t.Fatal("accepted mixed languages")
	}
	invalid := second
	invalid.Title = ""
	if _, err := SaveUniqueGeneratedBatch(ctx, db, []wire.Practice{base, invalid}, "owner", 2); err == nil {
		t.Fatal("accepted invalid second practice")
	}
	count("practices", 0)
	count("outbox", 0)
	count("refill_leases", 1)
	// An import fills one slot while generation is in progress.
	if err := Save(ctx, db, third); err != nil {
		t.Fatal(err)
	}
	if n, err := SaveUniqueGeneratedBatch(ctx, db, []wire.Practice{base, second}, "owner", 2); err != nil || n != 1 {
		t.Fatalf("saved %d, want 1: %v", n, err)
	}
	count("practices", 2)
	count("outbox", 2)
	count("refill_leases", 0)
	if _, err := SaveUniqueGeneratedBatch(ctx, db, []wire.Practice{second}, "owner", 2); err == nil {
		t.Fatal("reused consumed reservation")
	}
}

func TestSaveUniqueGeneratedBatch(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	base := wire.Practice{ID: "a", Lang: "en", Title: "기차", Situation: "역", Category: "여행·이동", CreatedAt: 1, Lines: []wire.Line{
		{Text: "Hurry up.", Translation: "서둘러.", Uses: []wire.Usage{{Start: 0, End: 5, Surface: "Hurry", Lemma: "hurry", Sense: "rush", Meaning: "서두르다"}}},
		{Mine: true, Text: "OK.", Translation: "그래.", Uses: []wire.Usage{}},
	}}
	if err := Save(ctx, db, base); err != nil {
		t.Fatal(err)
	}
	duplicate := base
	duplicate.ID, duplicate.Situation = "dup", "다른 역"
	second := base
	second.ID, second.Situation = "b", "공항"
	second.Lines = append([]wire.Line(nil), base.Lines...)
	second.Lines[1].Text = "Certainly."
	batchDuplicate := second
	batchDuplicate.ID, batchDuplicate.Situation = "dup2", "항구"
	third := base
	third.ID, third.Situation = "c", "항구 여행"
	third.Lines = append([]wire.Line(nil), base.Lines...)
	third.Lines[1].Text = "Of course."
	reserve := func() {
		t.Helper()
		ok, err := ReserveGeneration(ctx, db, "en", "owner", 3)
		if err != nil || !ok {
			t.Fatalf("reserve: %v, %v", ok, err)
		}
	}
	count := func(table string, want int) {
		t.Helper()
		var got int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&got); err != nil || got != want {
			t.Fatalf("%s count = %d, want %d, error %v", table, got, want, err)
		}
	}
	reserve()
	invalid := third
	invalid.Title = ""
	if _, err := SaveUniqueGeneratedBatch(ctx, db, []wire.Practice{second, invalid}, "owner", 3); err == nil {
		t.Fatal("accepted invalid practice")
	}
	count("practices", 1)
	count("outbox", 1)
	count("situations", 1)
	count("refill_leases", 1)
	n, err := SaveUniqueGeneratedBatch(ctx, db, []wire.Practice{duplicate, second, batchDuplicate, third}, "owner", 3)
	if err != nil || n != 2 {
		t.Fatalf("saved %d, want 2: %v", n, err)
	}
	count("practices", 3)
	count("outbox", 3)
	count("situations", 3)
	count("refill_leases", 0)
}
