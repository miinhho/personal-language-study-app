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

// Exercise the same daily path used by the CLI without contacting an adapter.
func TestStockMaintenanceFirstPublication(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &serverAdapter{lang: "en"}
	source := maintenanceSource(db, "en", 40, a.generate, dayClock(0))
	if err := dailyPass(ctx, db, soakLexicon(t), "en", source); err != nil {
		t.Fatal(err)
	}
	if n, err := learner.Unread(ctx, db, "en"); err != nil || n != 3 {
		t.Fatalf("stock=%d %v", n, err)
	}
	used, err := publication.DailyCallsForDay(ctx, db, "en", testDay(0).Format(time.DateOnly))
	if err != nil || used != a.productions+a.reviews+a.checks || a.reviews < 3 || a.checks != 3 {
		t.Fatalf("calls=%d adapter=%+v err=%v", used, a, err)
	}
}

// Run with STUDY_SOAK_TEST=1. The cold scenario includes outages. The
// provisioned scenario starts with a full shelf and normal service.
func TestStockMaintenanceSoak(t *testing.T) {
	if os.Getenv("STUDY_SOAK_TEST") != "1" {
		t.Skip("set STUDY_SOAK_TEST=1 to run the virtual day simulation")
	}
	lex := soakLexicon(t)
	for _, provisioned := range []bool{false, true} {
		t.Run(fmt.Sprintf("provisioned=%t", provisioned), func(t *testing.T) {
			ctx := t.Context()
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
			if provisioned {
				// Seven days at the default 3/day fill the 21-item shelf.
				for day := 0; day < 7; day++ {
					for _, lang := range []string{"en", "ja"} {
						source := maintenanceSource(db, lang, 40, adapters[lang].generate, dayClock(day))
						if err := dailyPass(ctx, db, lex, lang, source); err != nil {
							t.Fatalf("provision day %d %s: %v", day, lang, err)
						}
					}
				}
			}
			type totals struct{ demand, served, missing, restarts, published int }
			stats := map[string]*totals{"en": {}, "ja": {}}
			for day := 0; day < 130; day++ {
				actual := day
				if provisioned {
					actual += 7
				}
				if day > 0 && day%9 == 0 {
					if err := db.Close(); err != nil {
						t.Fatal(err)
					}
					db, err = database.Open(ctx, path)
					if err != nil {
						t.Fatal(err)
					}
					for _, s := range stats {
						s.restarts++
					}
				}
				for offset, lang := range []string{"en", "ja"} {
					a, s := adapters[lang], stats[lang]
					demand := 1 + (day*7+offset*2)%3
					s.demand += demand
					for i := 0; i < demand; i++ {
						var id string
						err := db.QueryRowContext(ctx, `SELECT p.id FROM practices p WHERE p.lang=?
                            AND NOT EXISTS(SELECT 1 FROM events e WHERE e.practice=p.id AND e.kind='open' AND e.lang=p.lang)
                            ORDER BY p.created_at,p.id LIMIT 1`, lang).Scan(&id)
						if errors.Is(err, sql.ErrNoRows) {
							s.missing++
							continue
						}
						if err != nil {
							t.Fatal(err)
						}
						at := testDay(actual).Add(time.Duration(i) * time.Minute)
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
						s.served++
					}
					a.outage = !provisioned && ((day >= 13 && day <= 21) || (day >= 48 && day <= 56) || (day >= 84 && day <= 89) || (day >= 102 && day <= 105))
					source := maintenanceSource(db, lang, 40, a.generate, dayClock(actual))
					err := dailyPass(ctx, db, lex, lang, source)
					if err != nil && !(a.outage && strings.Contains(err.Error(), "simulated adapter outage")) {
						t.Fatalf("day %d %s: %v", day, lang, err)
					}
					used, err := publication.DailyCallsForDay(ctx, db, lang, testDay(actual).Format(time.DateOnly))
					if err != nil || used > 40 {
						t.Fatalf("day %d %s calls=%d %v", day, lang, used, err)
					}
					plan, err := publication.DailyPlan(ctx, db, lang, testDay(actual).Format(time.DateOnly))
					if err != nil || plan == nil || plan.Published > 3 || plan.Published > len(plan.Assignments) {
						t.Fatalf("day %d %s plan=%+v %v", day, lang, plan, err)
					}
					if !a.outage && plan.Published != len(plan.Assignments) {
						t.Fatalf("healthy day %d %s published %d/%d with %d calls", day, lang, plan.Published, len(plan.Assignments), used)
					}
					stock, err := learner.Unread(ctx, db, lang)
					if err != nil || stock > 21 {
						t.Fatalf("day %d %s stock=%d %v", day, lang, stock, err)
					}
				}
			}
			for _, lang := range []string{"en", "ja"} {
				s, a := stats[lang], adapters[lang]
				var published, outbox, opens, leases, categories int
				err := db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM practices WHERE lang=?1),
                    (SELECT count(*) FROM outbox o JOIN practices p ON p.id=o.id WHERE p.lang=?1),
                    (SELECT count(*) FROM events WHERE lang=?1 AND kind='open'),
                    (SELECT count(*) FROM refill_leases WHERE lang=?1),
                    (SELECT count(DISTINCT s.category) FROM practices p JOIN situations s ON s.id=p.situation WHERE p.lang=?1)`, lang).
					Scan(&published, &outbox, &opens, &leases, &categories)
				if err != nil {
					t.Fatal(err)
				}
				stock, err := learner.Unread(ctx, db, lang)
				if err != nil {
					t.Fatal(err)
				}
				s.published = published
				if s.demand != s.served+s.missing || opens != s.served || published != s.served+stock || outbox != published || leases != 0 || categories < 5 {
					t.Fatalf("%s inconsistent %+v stock=%d outbox=%d opens=%d leases=%d categories=%d", lang, s, stock, outbox, opens, leases, categories)
				}
				if provisioned && s.missing != 0 {
					t.Fatalf("%s provisioned shortages: %+v", lang, s)
				}
				if !provisioned && s.missing == 0 {
					t.Fatalf("%s outage did not exhaust stock", lang)
				}
				if a.reviews == 0 || a.productions < a.reviews || a.checks != published {
					t.Fatalf("%s review path not exercised", lang)
				}
				t.Logf("%s %+v stock=%d categories=%d productions=%d reviews=%d revisions=%d checks=%d", lang, *s, stock, categories, a.productions, a.reviews, a.revisions, a.checks)
			}
		})
	}
}
