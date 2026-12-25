package database

import (
	"path/filepath"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestAtomicPublicationAndUnread(t *testing.T) {
	ctx := t.Context()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "study.db"))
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
		if got, err := Unread(ctx, db, "en"); err != nil || got != n {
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
	p.ID = "b"
	if err := Save(ctx, db, p); err == nil {
		t.Fatal("duplicate dialogue accepted under new ID")
	}
	exec(`UPDATE outbox SET acked_at=41;
    INSERT INTO events VALUES('b','{"kind":"bookmark","lang":"en","practiceId":"a"}',45)`)
	count(1)
	exec(`INSERT INTO events VALUES('o','{"kind":"open","lang":"en","practiceId":"a"}',46)`)
	count(0)
}
