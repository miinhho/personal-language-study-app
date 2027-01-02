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

func TestPublicationReservesOnlyTextbookPracticeIDs(t *testing.T) {
	ctx, db := t.Context(), openDailyStore(t)
	p := reviewPractice("grammar_topic_v1", "Certainly.")
	if err := Save(ctx, db, p); err == nil {
		t.Fatal("published an English dialogue with a Japanese textbook ID")
	}
	var practices, deliveries int
	if err := db.QueryRow("SELECT (SELECT count(*) FROM practices), (SELECT count(*) FROM outbox)").Scan(&practices, &deliveries); err != nil {
		t.Fatal(err)
	}
	if practices != 0 || deliveries != 0 {
		t.Fatalf("textbook collision left %d practices and %d deliveries", practices, deliveries)
	}
	p.ID = "grammar_custom"
	if err := Save(ctx, db, p); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := db.QueryRow("SELECT id FROM practices JOIN outbox USING(id) WHERE acked_at IS NULL").Scan(&id); err != nil || id != p.ID {
		t.Fatalf("queued practice = %q, %v", id, err)
	}
}

func TestDuplicateImportLeavesNoOrphanedSituation(t *testing.T) {
	ctx, db := t.Context(), openDailyStore(t)
	if err := Save(ctx, db, reviewPractice("original", "Certainly.")); err != nil {
		t.Fatal(err)
	}
	duplicate := reviewPractice("duplicate", "  CERTAINLY. ")
	duplicate.Situation = "다른 위치"
	if err := Save(ctx, db, duplicate); !errors.Is(err, ErrDuplicatePractice) {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow("SELECT count(*) FROM situations").Scan(&n); err != nil || n != 1 {
		t.Fatalf("duplicate left situations: %d %v", n, err)
	}
}
