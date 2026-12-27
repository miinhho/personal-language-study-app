package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// A deterministic adapter exercises the actual staging and review paths. The
// fixture rotates dictionary senses so stock diversity checks remain enabled.
type soakWord struct{ en, ja, kana string }

// Each category has a concrete vocabulary fixture for the simulated writer.
var soakTopics = map[string]soakWord{
	"일상": {"umbrella", "傘", "かさ"}, "교통": {"train", "電車", "でんしゃ"},
	"여행·숙박": {"hotel", "ホテル", "ほてる"},
	"카페·식당": {"coffee", "コーヒー", "こーひー"}, "친구·관계": {"birthday", "誕生日", "たんじょうび"},
	"업무": {"report", "報告書", "ほうこくしょ"}, "쇼핑": {"receipt", "レシート", "れしーと"},
	"학교·학습": {"dictionary", "辞書", "じしょ"}, "건강·진료": {"appointment", "予約", "よやく"},
	"취미·여가": {"guitar", "ギター", "ぎたー"}, "생활 서비스": {"package", "荷物", "にもつ"},
}

var soakKorean = map[string]string{
	"umbrella": "우산", "train": "기차", "hotel": "호텔", "coffee": "커피", "birthday": "생일",
	"report": "보고서", "receipt": "영수증", "dictionary": "사전", "appointment": "예약", "guitar": "기타", "package": "소포",
}

func soakLexicon(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lexicon.sqlite")
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE senses(id,lang,lemma,gloss,reading);
        CREATE TABLE forms(lemma,sense);
        CREATE TABLE relations(source,target,kind,score);
        CREATE TABLE usage_hints(sense,part_of_speech,register_note,synset_example);`)
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range soakTopics {
		for _, lang := range []string{"en", "ja"} {
			lemma, reading := word.en, ""
			if lang == "ja" {
				lemma, reading = word.ja, word.kana
			}
			id := lang + ":" + word.en
			if _, err := db.Exec("INSERT INTO senses VALUES(?,?,?,?,?)", id, lang, lemma, word.en, reading); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec("INSERT INTO usage_hints VALUES(?,'noun','','')", id); err != nil {
				t.Fatal(err)
			}
		}
	}
	return path
}

func soakKanaNumber(n int) string {
	parts := []string{"ぜろ", "いち", "に", "さん", "よん", "ご", "ろく", "なな", "はち", "きゅう"}
	var out strings.Builder
	for _, digit := range fmt.Sprint(n) {
		out.WriteString(parts[digit-'0'])
	}
	return out.String()
}

// Exercise cold start, an outage that empties the shelf and recovery in CI.
// The extended run also tests a prefilled library and repeated outages.
func TestStockMaintenanceSoak(t *testing.T) {
	days := 23
	if os.Getenv("STUDY_SOAK_TEST") == "1" {
		days = 130
		t.Run("provisioned", func(t *testing.T) { simulateStock(t, days, true) })
	}
	t.Run("cold", func(t *testing.T) { simulateStock(t, days, false) })
}

type stockLedger struct {
	stock, demand, served, published      int
	coldMisses, outageMisses, failedCalls int
}

func simulateStock(t *testing.T, days int, provisioned bool) {
	ctx := t.Context()
	lex := soakLexicon(t)
	path := filepath.Join(t.TempDir(), "study.sqlite")
	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if db != nil {
			db.Close()
		}
	}()
	adapters := map[string]*serverAdapter{"en": {lang: "en", rejectSometimes: true}, "ja": {lang: "ja", rejectSometimes: true}}
	stats := map[string]*stockLedger{"en": {}, "ja": {}}
	firstDay := 0
	if provisioned {
		firstDay = -7 // Fill the shelf through the same schedule, without demand.
	}
	for day := firstDay; day < days; day++ {
		if day > 0 && day%9 == 0 {
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			db, err = database.Open(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
		}
		outage := !provisioned && ((day >= 13 && day <= 21) || (day >= 48 && day <= 56) || (day >= 84 && day <= 89) || (day >= 102 && day <= 105))
		for offset, lang := range []string{"en", "ja"} {
			a, s := adapters[lang], stats[lang]
			demand := 0
			if day >= 0 {
				demand = 1 + (day*7+offset*2)%3
			}
			// Only the simulated calendar and demand drive the expected stock.
			// Never infer a target from the production plan or its unread count.
			wantServed := min(s.stock, demand)
			served := openAvailable(t, db, lang, day, demand)
			if served != wantServed {
				t.Fatalf("day %d %s served %d/%d, want %d", day, lang, served, demand, wantServed)
			}
			s.demand += demand
			s.served += served
			s.stock -= wantServed
			if day == 0 {
				s.coldMisses = demand - served
			} else if outage {
				s.outageMisses += demand - served
			}
			wantPlanned := min(3, 21-s.stock)
			wantPublished := wantPlanned
			if outage {
				wantPublished = 0
			}
			s.stock += wantPublished
			s.published += wantPublished

			a.outage = outage
			before := a.productions + a.reviews + a.checks
			source := maintenanceSource(db, lang, 40, a.generate, dayClock(day))
			err := dailyPass(ctx, db, lex, lang, source)
			wantCalls := a.productions + a.reviews + a.checks - before
			if outage && wantPlanned > 0 {
				if !errors.Is(err, errAdapterOutage) {
					t.Fatalf("day %d %s expected adapter failure, got %v", day, lang, err)
				}
				s.failedCalls++
				wantCalls = 1
			} else if err != nil {
				t.Fatalf("day %d %s: %v", day, lang, err)
			}
			date := testDay(day).Format(time.DateOnly)
			used, err := publication.DailyCallsForDay(ctx, db, lang, date)
			if err != nil || used != wantCalls || used > 40 {
				t.Fatalf("day %d %s calls=%d want %d: %v", day, lang, used, wantCalls, err)
			}
			plan, err := publication.DailyPlan(ctx, db, lang, date)
			if err != nil || plan == nil {
				t.Fatalf("day %d %s missing plan: %v", day, lang, err)
			}
			if plan.Published != wantPublished || len(plan.Assignments) != wantPlanned {
				t.Fatalf("day %d %s published %d/%d, want %d/%d", day, lang, plan.Published, len(plan.Assignments), wantPublished, wantPlanned)
			}
			stock, err := learner.Unread(ctx, db, lang)
			if err != nil || stock != s.stock {
				t.Fatalf("day %d %s stock=%d want %d: %v", day, lang, stock, s.stock, err)
			}
		}
	}
	for _, lang := range []string{"en", "ja"} {
		s, a := stats[lang], adapters[lang]
		var published, outbox, opens, leases int
		err := db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM practices WHERE lang=?1),
            (SELECT count(*) FROM outbox o JOIN practices p ON p.id=o.id WHERE p.lang=?1),
            (SELECT count(*) FROM events WHERE lang=?1 AND kind='open'),
            (SELECT count(*) FROM refill_leases WHERE lang=?1)`, lang).
			Scan(&published, &outbox, &opens, &leases)
		if err != nil || opens != s.served || published != s.published || outbox != s.published || leases != 0 {
			t.Fatalf("%s want %+v; got published=%d outbox=%d opens=%d leases=%d: %v", lang, s, published, outbox, opens, leases, err)
		}
		if !provisioned && (s.failedCalls == 0 || s.outageMisses == 0) {
			t.Fatalf("%s did not exercise an outage with unmet demand: %+v", lang, s)
		}
		if a.revisions == 0 || a.productions != published+a.revisions || a.reviews != a.productions || a.checks != published {
			t.Fatalf("%s expected a review per draft, an edit per revision and one transcript check per publication: published=%d adapter=%+v", lang, published, a)
		}
		t.Logf("%s %+v missed=%d revisions=%d", lang, *s, s.demand-s.served, a.revisions)
	}
}

func openAvailable(t *testing.T, db *sql.DB, lang string, day, demand int) int {
	t.Helper()
	ctx := t.Context()
	for i := 0; i < demand; i++ {
		var id string
		err := db.QueryRowContext(ctx, `SELECT p.id FROM practices p WHERE p.lang=?
            AND NOT EXISTS(SELECT 1 FROM events e WHERE e.practice=p.id AND e.kind='open' AND e.lang=p.lang)
            ORDER BY p.created_at,p.id LIMIT 1`, lang).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return i
		}
		if err != nil {
			t.Fatal(err)
		}
		at := testDay(day).Add(time.Duration(i) * time.Minute)
		ms := at.UnixMilli()
		e := wire.Event{ID: fmt.Sprintf("open_%s_%d_%d", lang, day, i), Lang: lang, Kind: "open", At: ms,
			Day: at.Format(time.DateOnly), PracticeID: id, Progress: &wire.Progress{PracticeID: id, FirstAt: &ms, LastAt: &ms}}
		raw, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		if err := delivery.StoreEvent(ctx, db, e.ID, string(raw)); err != nil {
			t.Fatal(err)
		}
	}
	return demand
}
