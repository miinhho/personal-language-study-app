package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
)

var serverNumber = regexp.MustCompile(`(?:reference number is |案内番号は)([0-9]+)`)
var errAdapterOutage = errors.New("simulated adapter outage")

const coherencePrefix = "You are a critical native dialogue editor"
const coherent = `{"question":"무엇을 확인해 달라는 요청인가?","answer":"확인 대상과 안내 번호를 제시한다.","gap":""}`
const incoherent = `{"question":"시간을 묻는가?","answer":"장소를 알려 준다.","gap":"시간을 물었는데 장소로 답합니다."}`

// serverAdapter models the writer, independent review and final coherence check.
// Its dictionary entries are provided by soakLexicon.
type serverAdapter struct {
	mu                                              sync.Mutex
	lang                                            string
	serial, productions, reviews, revisions, checks int
	day                                             int
	outage, failReview, rejectSometimes             bool
}

func (a *serverAdapter) generate(ctx context.Context, prompt string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if a.outage {
		return "", errAdapterOutage
	}
	if strings.HasPrefix(prompt, "Produce one") {
		var data struct {
			Lang       string `json:"lang"`
			Assignment struct {
				Category string `json:"category"`
			} `json:"assignment"`
			Feedback string `json:"feedback"`
		}
		_, raw, ok := strings.Cut(prompt, "Production data: ")
		if !ok {
			return "", errors.New("missing production data")
		}
		if err := json.NewDecoder(strings.NewReader(raw)).Decode(&data); err != nil {
			return "", err
		}
		a.productions++
		a.serial++
		if strings.HasPrefix(prompt, "Produce one corrected") && data.Feedback != "" {
			a.revisions++
		}
		n := a.serial
		word, ok := soakTopics[data.Assignment.Category]
		if !ok {
			return "", fmt.Errorf("no fixture for category %q", data.Assignment.Category)
		}
		lang := data.Lang
		if lang == "" {
			lang = a.lang
		}
		lemma, sense := word.en, lang+":"+word.en
		if lang == "ja" {
			lemma = word.ja
		}
		meaning := soakKorean[word.en]
		use := map[string]any{"surface": lemma, "lemma": lemma, "sense": sense, "meaning": meaning}
		line := func(text, translation, reading string, mine bool, uses, chunks []any) map[string]any {
			if uses == nil {
				uses = []any{}
			}
			if chunks == nil {
				chunks = []any{}
			}
			return map[string]any{"text": text, "translation": translation, "reading": reading, "mine": mine, "uses": uses, "chunks": chunks}
		}
		var lines []map[string]any
		if lang == "ja" {
			lines = []map[string]any{
				line("どうしましたか？", "무슨 일이에요?", "どうしましたか？", false, nil, nil),
				line(fmt.Sprintf("%sを確認してもらえますか？案内番号は%dです。", lemma, n), meaning+" 확인을 부탁드려도 될까요?", soakReading(lemma)+"をかくにんしてもらえますか？あんないばんごうは"+soakKanaNumber(n)+"です。", true, []any{use}, []any{map[string]any{"surface": "確認してもらえますか", "meaning": "확인해 주실 수 있나요"}}),
			}
		} else {
			lines = []map[string]any{
				line("What seems to be the problem?", "무슨 문제가 있나요?", "", false, nil, nil),
				line(fmt.Sprintf("Could you check the %s? The reference number is %d.", lemma, n), meaning+" 확인을 부탁드려도 될까요?", "", true, []any{use}, []any{map[string]any{"surface": "Could you check", "meaning": "확인해 주시겠어요"}}),
			}
		}
		out := map[string]any{"title": fmt.Sprintf("%s 확인 요청 %d", meaning, n), "category": data.Assignment.Category, "situation": fmt.Sprintf("%s 확인을 부탁할 때 %d", meaning, n), "lines": lines}
		b, err := json.Marshal(out)
		return string(b), err
	}
	if strings.HasPrefix(prompt, "Review one") {
		a.reviews++
		if a.failReview {
			a.failReview = false
			return "", errors.New("simulated review failure")
		}
		if a.rejectSometimes {
			if m := serverNumber.FindStringSubmatch(prompt); len(m) == 2 {
				var n int
				fmt.Sscan(m[1], &n)
				if n%17 == 0 {
					return `{"listeners":[["A"],["B"]],"quotedAudience":[],"categoryConflict":"","participants":["B","A"],"literal":"Meeting","setup":"","dialogue":"대화의 목적을 더 분명히 하세요.","cards":[],"replace":false}`, nil
				}
			}
		}
		return `{"listeners":[["A"],["B"]],"quotedAudience":[],"categoryConflict":"","participants":["B","A"],"literal":"Meeting","setup":"","dialogue":"","cards":[],"replace":false}`, nil
	}
	if strings.HasPrefix(prompt, coherencePrefix) {
		a.checks++
		if !serverNumber.MatchString(prompt) {
			return "", errors.New("coherence check missing the draft")
		}
		return coherent, nil
	}
	return "", fmt.Errorf("unexpected prompt %.80s", prompt)
}

func soakReading(lemma string) string {
	for _, word := range soakTopics {
		if word.ja == lemma {
			return word.kana
		}
	}
	return lemma
}

func TestDailyBudgetResumesDraftAfterRestart(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "study.sqlite")
	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	lex := soakLexicon(t)
	a := &serverAdapter{lang: "en"}
	source := maintenanceSource(db, "en", 1, a.generate, dayClock(0))
	if err := dailyPass(ctx, db, lex, "en", source); !errors.Is(err, errDailyCalls) {
		t.Fatalf("first day: %v", err)
	}
	status, err := dailyStatus(ctx, db, "en", testDay(0).Format(time.DateOnly))
	if err != nil || !strings.Contains(status, "0/3 published, 3 remaining, ACP calls=1") {
		t.Fatalf("status=%s %v", status, err)
	}
	if n, err := publication.DailyCallsForDay(ctx, db, "en", testDay(0).Format("2006-01-02")); err != nil || n != 1 {
		t.Fatalf("calls=%d %v", n, err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	source = maintenanceSource(db, "en", 1, a.generate, dayClock(0))
	if err := dailyPass(ctx, db, lex, "en", source); !errors.Is(err, errDailyCalls) {
		t.Fatalf("same budget: %v", err)
	}
	source = maintenanceSource(db, "en", 9, a.generate, dayClock(0))
	if err := dailyPass(ctx, db, lex, "en", source); err != nil {
		t.Fatal(err)
	}
	if a.productions != 3 || a.reviews != 3 || a.checks != 3 {
		t.Fatalf("draft regenerated: %+v", a)
	}
	if n, err := learner.Unread(ctx, db, "en"); err != nil || n != 3 {
		t.Fatalf("stock=%d %v", n, err)
	}
}

func TestRestartAfterCoherenceFailureRetriesOnlyTheTranscript(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "study.sqlite")
	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lex := soakLexicon(t)
	a := &serverAdapter{lang: "ja"}
	offline := errors.New("transcript checker offline")
	var transcript string
	fail := func(ctx context.Context, prompt string) (string, error) {
		if strings.HasPrefix(prompt, coherencePrefix) {
			transcript = prompt
			return "", offline
		}
		return a.generate(ctx, prompt)
	}
	source := maintenanceSource(db, "ja", 3, fail, dayClock(0))
	if err := dailyPass(ctx, db, lex, "ja", source); !errors.Is(err, offline) {
		t.Fatal(err)
	}
	if n, err := learner.Unread(ctx, db, "ja"); err != nil || n != 0 {
		t.Fatal("published before the transcript passed", n, err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	resume := func(ctx context.Context, prompt string) (string, error) {
		if a.checks == 0 && prompt != transcript {
			t.Fatal("restart did not resume the same transcript")
		}
		return a.generate(ctx, prompt)
	}
	// The failed call is still charged across process restart.
	source = maintenanceSource(reopened, "ja", 3, resume, dayClock(0))
	if err := dailyPass(ctx, reopened, lex, "ja", source); !errors.Is(err, errDailyCalls) {
		t.Fatal(err)
	}
	source = maintenanceSource(reopened, "ja", 10, resume, dayClock(0))
	if err := dailyPass(ctx, reopened, lex, "ja", source); err != nil {
		t.Fatal(err)
	}
	if a.productions != 3 || a.reviews != 3 || a.checks != 3 {
		t.Fatalf("unexpected manuscript or review replay: %+v", a)
	}
	var checked int
	if err := reopened.QueryRow(`SELECT count(DISTINCT p.id) FROM practices p
        JOIN generation_history g ON g.run_id=p.id AND g.stage='coherence'
        WHERE p.lang='ja' AND json_extract(g.payload,'$.decision')='approve'
        AND json_extract(g.payload,'$.report.gap')=''`).Scan(&checked); err != nil || checked != 3 {
		t.Fatal(checked, err)
	}
}

func TestUnfinishedDayIsNotBackfilled(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lex := soakLexicon(t)
	a := &serverAdapter{lang: "en", failReview: true}
	if err := dailyPass(ctx, db, lex, "en", maintenanceSource(db, "en", 40, a.generate, dayClock(0))); err == nil {
		t.Fatal("expected review failure")
	}
	if err := dailyPass(ctx, db, lex, "en", maintenanceSource(db, "en", 40, a.generate, dayClock(5))); err != nil {
		t.Fatal(err)
	}
	if n, err := learner.Unread(ctx, db, "en"); err != nil || n != 3 {
		t.Fatalf("backfill stock=%d %v", n, err)
	}
	if a.productions != 4 || a.reviews != 4 || a.checks != 3 {
		t.Fatalf("old draft reused: %+v", a)
	}
}

func TestMidnightStopsBeforeChargingAnotherCall(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lex := soakLexicon(t)
	now := testDay(0)
	a := &serverAdapter{lang: "en"}
	generate := func(ctx context.Context, prompt string) (string, error) {
		raw, err := a.generate(ctx, prompt)
		if strings.HasPrefix(prompt, "Produce one") {
			now = testDay(1)
		}
		return raw, err
	}
	source := maintenanceSource(db, "en", 40, generate, func() time.Time { return now })
	if err := dailyPass(ctx, db, lex, "en", source); !errors.Is(err, errIncomplete) {
		t.Fatal(err)
	}
	for day, want := range map[int]int{0: 1, 1: 0} {
		n, err := publication.DailyCallsForDay(ctx, db, "en", testDay(day).Format(time.DateOnly))
		if err != nil || n != want {
			t.Fatalf("day %d calls=%d want=%d: %v", day, n, want, err)
		}
	}
	if a.productions != 1 || a.reviews != 0 || a.checks != 0 {
		t.Fatalf("crossed midnight: %+v", a)
	}
}
