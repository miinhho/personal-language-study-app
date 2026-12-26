package generator

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

func studyDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := database.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestRefillReservationAcrossProcesses(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	path := filepath.Join(t.TempDir(), "study.db")
	first, second := studyDB(t, path), studyDB(t, path)
	// Independent connections can still accept imports during generation.
	err := refillFixture(ctx, first, lex, "en", 1, func(context.Context, string) (string, error) {
		err := refillFixture(ctx, second, lex, "en", 1, func(context.Context, string) (string, error) {
			t.Fatal("duplicate generation request")
			return "", nil
		})
		if err == nil || !strings.Contains(err.Error(), "already in progress") {
			t.Fatalf("second scheduler: %v", err)
		}
		imported, err := Parse(ctx, lex, strings.NewReader(firstTurns+"]}"), "")
		if err != nil {
			t.Fatal(err)
		}
		if err := database.Save(ctx, second, imported); err != nil {
			t.Fatal(err)
		}
		return draft, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := database.Unread(ctx, first, "en"); err != nil || n != 1 {
		t.Fatalf("import filled demand, stock=%d err=%v", n, err)
	}
}

func TestRefillRecovery(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
	canceled, cancel := context.WithCancel(ctx)
	defer cancel()
	err := refillFixture(canceled, db, lex, "en", 1, func(context.Context, string) (string, error) {
		cancel()
		return "", context.Canceled
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, takeover := range []bool{false, true} {
		err := refillFixture(ctx, db, lex, "en", 1, func(context.Context, string) (string, error) {
			if takeover {
				_, err := db.Exec("UPDATE refill_leases SET owner='next'")
				return draft, err
			}
			_, err := db.Exec("UPDATE refill_leases SET expires_at=0")
			return draft, err
		})
		if err == nil || !strings.Contains(err.Error(), "expired") {
			t.Fatalf("takeover=%t: stale publication accepted or retry blocked: %v", takeover, err)
		}
	}
	var owner string
	if err := db.QueryRow("SELECT owner FROM refill_leases WHERE lang='en'").Scan(&owner); err != nil || owner != "next" {
		t.Fatalf("stale client removed live owner: %q %v", owner, err)
	}
	if _, err := db.Exec("UPDATE refill_leases SET expires_at=0"); err != nil {
		t.Fatal(err)
	}
	calls := 0
	if err := refillFixture(ctx, db, lex, "en", 1, func(context.Context, string) (string, error) {
		calls++
		return draft, nil
	}); err != nil || calls != 1 {
		t.Fatalf("abandoned reservation: %d calls %v", calls, err)
	}
}

func TestLongHistoryFavorsRecentDistinctPracticeAndUncoveredSenses(t *testing.T) {
	db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
	// A heavily repeated old topic and one recent dialogue on repeat must
	// not outweigh a sustained change in interest. Delivery order is reversed.
	_, err := db.Exec(`INSERT INTO situations VALUES(1,'일상','오래된 관심사'),(2,'여행·이동','새 관심사');
        WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<101)
        INSERT INTO practices SELECT 'p'||i, 'en','제목'||i, CASE WHEN i BETWEEN 78 AND 100 THEN 2 ELSE 1 END, i,'f'||i FROM n;
        INSERT INTO events SELECT 'open'||id,json_object('kind','open','lang','en','practiceId',id,'at',created_at),200-created_at FROM practices;
        WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<10000)
        INSERT INTO events SELECT 'repeat'||i,json_object('kind','repeat','lang','en','practiceId','p101','at',101+i),20000-i FROM n;
        INSERT INTO events VALUES
          ('a','{"kind":"collect","lang":"en","practiceId":"p101","at":200,"wordId":"w1","source":{"usage":{"sense":"rail"}}}',200),
          ('b','{"kind":"collect","lang":"en","practiceId":"p101","at":201,"wordId":"w2","source":{"usage":{"sense":"teach"}}}',201),
          ('c','{"kind":"collect","lang":"ja","at":202,"wordId":"w3","source":{"usage":{"sense":"japanese"}}}',202),
          ('d','{"kind":"collect","lang":"en","at":203,"wordId":"w4","source":{"usage":{"sense":"manual:free"}}}',203);
        INSERT INTO utterances VALUES('p101',0,1,'train train','기차 훈련','');
        INSERT INTO usages VALUES('p101',0,0,5,'train','train','rail','기차'),('p101',0,6,11,'train','train','teach','훈련');
        INSERT INTO practices VALUES('waiting','en','재고',2,102,'waiting');
        INSERT INTO utterances VALUES('waiting',0,1,'train','기차','');
        INSERT INTO usages VALUES('waiting',0,0,5,'train','train','rail','기차');`)
	if err != nil {
		t.Fatal(err)
	}
	lex := lexicon(t)
	p, err := makePlan(t.Context(), db, lex, "en", 30_000)
	if err != nil {
		t.Fatal(err)
	}
	prompt, err := p.prompt("en", 1)
	if err != nil || !strings.Contains(prompt, `"interest":"여행·이동"`) || !strings.Contains(prompt, `"sense":"teach"`) ||
		!strings.Contains(prompt, `"stockLemmas":["train"]`) || strings.Contains(prompt, `"제목90"`) || !strings.Contains(prompt, `"제목91"`) {
		t.Fatalf("unexpected profile: %v %s", err, prompt)
	}
	if _, err := db.Exec(`INSERT INTO events VALUES('e','{"kind":"open","lang":"en","practiceId":"waiting","at":204}',204)`); err != nil {
		t.Fatal(err)
	}
	p, err = makePlan(t.Context(), db, lex, "en", 30_000)
	if err != nil || p.Target == nil || p.Target.Sense != "teach" || len(p.StockLemmas) != 0 {
		t.Fatalf("opening an offered practice must not displace the uncovered sense: %v %+v", err, p.Target)
	}
	if _, err := db.Exec(`INSERT INTO events VALUES('grade','{"kind":"grade","lang":"en","wordId":"w1","at":30001,"rating":1,"memory":{"due":40000}}',30001)`); err != nil {
		t.Fatal(err)
	}
	p, err = makePlan(t.Context(), db, lex, "en", 30001)
	if err != nil || p.Target == nil || p.Target.Sense != "rail" || !p.Target.Priority {
		t.Fatalf("new assessment did not renew demand: %v %+v", err, p.Target)
	}
}

func TestRefillRotatesEligibleSensesWithoutRegrading(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
	_, err := db.Exec(`INSERT INTO situations VALUES(1,'일상','역에서');
        INSERT INTO practices VALUES('old','en','기차',1,1,'old');
        INSERT INTO utterances VALUES('old',0,1,'train tram','기차 전차','');
        INSERT INTO usages VALUES('old',0,0,5,'train','train','rail','기차'),('old',0,6,10,'tram','tram','tram','전차');
        INSERT INTO events VALUES
          ('open','{"kind":"open","lang":"en","practiceId":"old","at":1}',1),
          ('a','{"kind":"collect","lang":"en","practiceId":"old","at":2,"wordId":"a","source":{"usage":{"sense":"rail"}}}',2),
          ('b','{"kind":"collect","lang":"en","practiceId":"old","at":3,"wordId":"b","source":{"usage":{"sense":"tram"}}}',3),
          ('grade-a','{"kind":"grade","lang":"en","wordId":"a","at":4,"rating":1,"memory":{"due":10}}',4),
          ('grade-b','{"kind":"grade","lang":"en","wordId":"b","at":5,"rating":2,"memory":{"due":20}}',5);`)
	if err != nil {
		t.Fatal(err)
	}
	if err := refillFixture(ctx, db, lex, "en", 1, func(_ context.Context, prompt string) (string, error) {
		if !strings.Contains(prompt, `"sense":"rail"`) {
			t.Fatalf("expected the earlier due sense first: %s", prompt)
		}
		return newEnglish, nil
	}); err != nil {
		t.Fatal(err)
	}
	// Reading the only new dialogue consumes stock without changing either grade.
	_, err = db.Exec(`INSERT INTO events SELECT 'read',json_object('kind','open','lang','en','practiceId',id,'at',30),30 FROM outbox`)
	if err != nil {
		t.Fatal(err)
	}
	for _, state := range []string{"difficult", "ungraded"} {
		if state == "ungraded" {
			if _, err := db.Exec("DELETE FROM events WHERE kind='grade'"); err != nil {
				t.Fatal(err)
			}
		}
		p, err := makePlan(ctx, db, lex, "en", 31)
		if err != nil || p.Target == nil || p.Target.Sense != "tram" {
			t.Fatalf("expected the other %s sense: %+v %v", state, p.Target, err)
		}
	}
}
