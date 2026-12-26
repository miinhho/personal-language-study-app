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
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// A deterministic adapter exercises the actual staging and review paths. The
// fixture rotates dictionary senses so stock diversity checks remain enabled.
type soakWord struct{ en, ja, kana string }

// The adapter assigns a distinct term to every candidate, including reserves
// that never enter stock. Rotate after several full refill windows.
var soakWords = func() []soakWord {
	var words []soakWord
	for _, base := range soakVehicles {
		words = append(words, base, soakWord{"express " + base.en, "急行" + base.ja, "きゅうこう" + base.kana}, soakWord{"local " + base.en, "地域" + base.ja, "ちいき" + base.kana})
	}
	return words
}()

var soakVehicles = []soakWord{
	{"train", "電車", "でんしゃ"}, {"bus", "バス", "ばす"}, {"taxi", "タクシー", "たくしー"},
	{"ferry", "フェリー", "ふぇりー"}, {"subway", "地下鉄", "ちかてつ"}, {"tram", "路面電車", "ろめんでんしゃ"},
	{"bicycle", "自転車", "じてんしゃ"}, {"airplane", "飛行機", "ひこうき"}, {"boat", "ボート", "ぼーと"},
	{"van", "バン", "ばん"}, {"truck", "トラック", "とらっく"}, {"car", "車", "くるま"},
	{"scooter", "スクーター", "すくーたー"}, {"ship", "船", "ふね"},
	{"helicopter", "ヘリコプター", "へりこぷたー"}, {"motorcycle", "オートバイ", "おーとばい"},
	{"minibus", "マイクロバス", "まいくろばす"}, {"coach", "長距離バス", "ちょうきょりばす"},
	{"jet", "ジェット機", "じぇっとき"}, {"plane", "旅客機", "りょかくき"},
	{"shuttle", "シャトル", "しゃとる"}, {"limo", "リムジン", "りむじん"},
	{"cab", "ハイヤー", "はいやー"}, {"moped", "モペッド", "もぺっど"},
	{"kayak", "カヤック", "かやっく"}, {"canoe", "カヌー", "かぬー"},
	{"yacht", "ヨット", "よっと"}, {"raft", "いかだ", "いかだ"},
	{"cruiser", "巡洋艦", "じゅんようかん"}, {"glider", "グライダー", "ぐらいだー"},
	{"airship", "飛行船", "ひこうせん"}, {"gondola", "ゴンドラ", "ごんどら"},
	{"monorail", "モノレール", "ものれーる"}, {"cable car", "ケーブルカー", "けーぶるかー"},
	{"funicular", "ケーブル鉄道", "けーぶるてつどう"}, {"minivan", "ミニバン", "みにばん"},
	{"ambulance", "救急車", "きゅうきゅうしゃ"}, {"fire engine", "消防車", "しょうぼうしゃ"},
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
	for _, word := range soakWords {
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
	// The learner's final turn includes this additional dictionary word,
	// allowing the soak to exercise the independent card-link review.
	if _, err := db.Exec(`INSERT INTO senses VALUES
		('en:stop','en','stop','a place where a bus or train stops',''),
		('ja:stop','ja','停留所','a place where a bus or train stops','ていりゅうじょ');
		INSERT INTO usage_hints VALUES ('en:stop','noun','',''),('ja:stop','noun','','');`); err != nil {
		t.Fatal(err)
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

// The simulation runs the production maintenance path against deterministic
// producer and reviewer responses. No external adapter is invoked.
func TestStockMaintenanceFirstPublication(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &serverAdapter{lang: "en"}
	source := maintenanceSource(ctx, db, "en", 40, a.generate)
	if err := maintenancePass(ctx, db, soakLexicon(t), "en", 3, 0, 3, source); err != nil {
		t.Fatal(err)
	}
	n, err := database.Unread(ctx, db, "en")
	if err != nil || n != 3 {
		t.Fatalf("stock=%d err=%v", n, err)
	}
	used, err := database.DailyCalls(ctx, db, "en")
	if err != nil || used != a.productions+a.reviews || a.reviews < 3 {
		t.Fatalf("calls=%d adapter=%+v err=%v", used, a, err)
	}
}

// Run with STUDY_SOAK_TEST=1 to simulate 130 days of real maintenance.
// The cold scenario includes outages, while the provisioned scenario tests
// normal service with a fully stocked reserve before the first learner opens.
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
			resetDay := func() {
				if _, err := db.ExecContext(ctx, "DELETE FROM daily_call_budget"); err != nil {
					t.Fatal(err)
				}
			}
			if provisioned {
				for day := 0; day < 10; day++ {
					resetDay()
					complete := true
					for _, lang := range []string{"en", "ja"} {
						a := adapters[lang]
						source := maintenanceSource(ctx, db, lang, 40, a.generate)
						err := maintenancePass(ctx, db, lex, lang, 28, 21, 3, source)
						if err != nil && !errors.Is(err, errDailyCalls) {
							t.Fatalf("provision %s: %v", lang, err)
						}
						stock, err := database.Unread(ctx, db, lang)
						if err != nil {
							t.Fatal(err)
						}
						complete = complete && stock == 28
					}
					if complete {
						break
					}
					if day == 9 {
						t.Fatal("initial provisioning did not complete")
					}
				}
			}
			type totals struct{ demand, served, missing, restarts, budgetStops, published int }
			stats := map[string]*totals{"en": {}, "ja": {}}
			for day := 0; day < 130; day++ {
				resetDay()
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
						at := time.Date(2026, 1, 1+day, 12, i, 0, 0, time.UTC)
						ms := at.UnixMilli()
						e := wire.Event{ID: fmt.Sprintf("open_%s_%d_%d", lang, day, i), Lang: lang, Kind: "open", At: ms,
							Day: at.Format(time.DateOnly), PracticeID: id, Progress: &wire.Progress{PracticeID: id, FirstAt: &ms, LastAt: &ms}}
						payload, err := json.Marshal(e)
						if err != nil {
							t.Fatal(err)
						}
						if err := database.StoreEvent(ctx, db, e.ID, string(payload)); err != nil {
							t.Fatal(err)
						}
						s.served++
					}
					a.outage = !provisioned && ((day >= 13 && day <= 21) || (day >= 48 && day <= 56) || (day >= 84 && day <= 89) || (day >= 102 && day <= 105))
					source := maintenanceSource(ctx, db, lang, 40, a.generate)
					err := maintenancePass(ctx, db, lex, lang, 28, 21, 3, source)
					if errors.Is(err, errDailyCalls) {
						s.budgetStops++
					} else if err != nil && !strings.Contains(err.Error(), "simulated adapter outage") {
						t.Fatalf("day %d %s: %v", day, lang, err)
					}
					used, err := database.DailyCalls(ctx, db, lang)
					if err != nil || used > 40 {
						t.Fatalf("day %d %s budget=%d: %v", day, lang, used, err)
					}
					stock, err := database.Unread(ctx, db, lang)
					if err != nil || stock > 28 {
						t.Fatalf("day %d %s stock=%d: %v", day, lang, stock, err)
					}
				}
			}
			for _, lang := range []string{"en", "ja"} {
				s, a := stats[lang], adapters[lang]
				var published, outbox, opens, leases int
				err := db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM practices WHERE lang=?1),
                    (SELECT count(*) FROM outbox o JOIN practices p ON p.id=o.id WHERE p.lang=?1),
                    (SELECT count(*) FROM events WHERE lang=?1 AND kind='open'),
                    (SELECT count(*) FROM refill_leases WHERE lang=?1)`, lang).Scan(&published, &outbox, &opens, &leases)
				if err != nil {
					t.Fatal(err)
				}
				stock, err := database.Unread(ctx, db, lang)
				if err != nil {
					t.Fatal(err)
				}
				s.published = published
				if s.demand != s.served+s.missing || opens != s.served || published != s.served+stock || outbox != published || leases != 0 {
					t.Fatalf("%s inconsistent totals %+v stock=%d outbox=%d opens=%d leases=%d", lang, s, stock, outbox, opens, leases)
				}
				if provisioned && s.missing != 0 {
					t.Fatalf("%s provisioned stock shortages: %+v", lang, s)
				}
				if !provisioned && s.missing == 0 {
					t.Fatalf("%s outage did not exhaust stock", lang)
				}
				if a.reviews == 0 || a.productions < a.reviews {
					t.Fatalf("%s review path not exercised", lang)
				}
				t.Logf("%s %+v stock=%d productions=%d reviews=%d revisions=%d", lang, *s, stock, a.productions, a.reviews, a.revisions)
			}
		})
	}
}
