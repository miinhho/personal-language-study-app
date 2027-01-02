package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
)

var errReviewFailure = errors.New("simulated review failure")
var errAdapterOutage = errors.New("simulated adapter outage")

const approved = `{"decision":"approve"}`
const rejected = `{"decision":"reject","reason":"대화 목적이 불분명합니다."}`

// serverAdapter models the writer and independent editor.
// Its dictionary entries are provided by soakLexicon.
type serverAdapter struct {
	mu                                  sync.Mutex
	lang                                string
	productions, reviews, rejections    int
	outage, failReview, rejectSometimes bool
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
		}
		_, raw, ok := strings.Cut(prompt, "Production data: ")
		if !ok {
			return "", errors.New("missing production data")
		}
		if err := json.NewDecoder(strings.NewReader(raw)).Decode(&data); err != nil {
			return "", err
		}
		a.productions++
		n := a.productions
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
		use := map[string]any{"surface": lemma, "lemma": lemma, "sense": sense, "meaning": meaning, "baseMeaning": meaning}
		line := func(text, translation, annotated string, mine bool, uses, chunks []any) map[string]any {
			if uses == nil {
				uses = []any{}
			}
			if chunks == nil {
				chunks = []any{}
			}
			l := map[string]any{"text": text, "translation": translation, "mine": mine, "uses": uses, "chunks": chunks}
			if annotated != "" {
				l["annotated"] = annotated
			}
			return l
		}
		var lines []map[string]any
		if lang == "ja" {
			base := lemma
			if strings.ContainsFunc(lemma, func(c rune) bool { return unicode.Is(unicode.Han, c) }) {
				base = fmt.Sprintf("[%s|%s]", lemma, word.kana)
			}
			annotated := fmt.Sprintf("%sを[確認|かくにん]してもらえますか？[案内番号|あんないばんごう]は[%d|%s]です。", base, n, soakKanaNumber(n))
			lines = []map[string]any{
				line("どうしましたか？", "무슨 일이에요?", "どうしましたか？", false, nil, nil),
				line(fmt.Sprintf("%sを確認してもらえますか？案内番号は%dです。", lemma, n), meaning+" 확인을 부탁드려도 될까요?", annotated, true, []any{use}, []any{map[string]any{"surface": "確認してもらえますか", "meaning": "확인해 주실 수 있나요"}}),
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
			return "", errReviewFailure
		}
		if a.rejectSometimes && a.reviews%17 == 0 {
			a.rejections++
			return rejected, nil
		}
		return approved, nil
	}
	return "", fmt.Errorf("unexpected prompt %.80s", prompt)
}

func TestLastCallCannotStartAnUnreviewableDraft(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "study.sqlite")
	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	lex := soakLexicon(t)
	a := &serverAdapter{lang: "en"}
	source := maintenanceSource(3, a.generate, dayClock(0))
	if err := dailyPass(ctx, db, lex, "en", source); !errors.Is(err, publication.ErrDailyCalls) {
		t.Fatalf("first day: %v", err)
	}
	status, err := dailyStatus(ctx, db, "en", testDay(0).Format(time.DateOnly), 0)
	if err != nil || !strings.Contains(status, "1/3 published, 2 remaining, ACP calls=2") {
		t.Fatalf("status=%s %v", status, err)
	}
	if n, err := publication.DailyCallsForDay(ctx, db, "en", testDay(0).Format("2006-01-02")); err != nil || n != 2 || a.productions != 1 || a.reviews != 1 {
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
	source = maintenanceSource(3, a.generate, dayClock(0))
	if err := dailyPass(ctx, db, lex, "en", source); !errors.Is(err, publication.ErrDailyCalls) {
		t.Fatalf("same budget: %v", err)
	}
	source = maintenanceSource(6, a.generate, dayClock(0))
	if err := dailyPass(ctx, db, lex, "en", source); err != nil {
		t.Fatal(err)
	}
	if a.productions != 3 || a.reviews != 3 {
		t.Fatalf("draft regenerated: %+v", a)
	}
	if n, err := learner.Unread(ctx, db, "en"); err != nil || n != 3 {
		t.Fatalf("stock=%d %v", n, err)
	}
}

func TestRestartAfterReviewFailureRetriesOnlyTheReview(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "study.sqlite")
	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lex := soakLexicon(t)
	a := &serverAdapter{lang: "ja"}
	offline := errors.New("reviewer offline")
	var reviewPrompt string
	fail := func(ctx context.Context, prompt string) (string, error) {
		if strings.HasPrefix(prompt, "Review one") {
			reviewPrompt = prompt
			return "", offline
		}
		return a.generate(ctx, prompt)
	}
	source := maintenanceSource(2, fail, dayClock(0))
	if err := dailyPass(ctx, db, lex, "ja", source); !errors.Is(err, offline) {
		t.Fatal(err)
	}
	if n, err := learner.Unread(ctx, db, "ja"); err != nil || n != 0 {
		t.Fatal("published before review", n, err)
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
		if a.reviews == 0 && prompt != reviewPrompt {
			t.Fatal("restart did not resume the same draft")
		}
		return a.generate(ctx, prompt)
	}
	// The failed call is still charged across process restart.
	source = maintenanceSource(2, resume, dayClock(0))
	if err := dailyPass(ctx, reopened, lex, "ja", source); !errors.Is(err, publication.ErrDailyCalls) {
		t.Fatal(err)
	}
	source = maintenanceSource(3, resume, dayClock(0))
	if err := dailyPass(ctx, reopened, lex, "ja", source); !errors.Is(err, publication.ErrDailyCalls) || a.productions != 1 || a.reviews != 1 {
		t.Fatal("last call should review the pending draft", err, a)
	}
	source = maintenanceSource(7, resume, dayClock(0))
	if err := dailyPass(ctx, reopened, lex, "ja", source); err != nil {
		t.Fatal(err)
	}
	if a.productions != 3 || a.reviews != 3 {
		t.Fatalf("unexpected manuscript or review replay: %+v", a)
	}
	var checked int
	if err := reopened.QueryRow(`SELECT count(DISTINCT p.id) FROM practices p
        JOIN generation_history g ON g.run_id=p.id AND g.stage='reviewer'
        WHERE p.lang='ja' AND json_extract(g.payload,'$.decision')='approve'`).Scan(&checked); err != nil || checked != 3 {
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
	if err := dailyPass(ctx, db, lex, "en", maintenanceSource(0, a.generate, dayClock(0))); err == nil {
		t.Fatal("expected review failure")
	}
	if err := dailyPass(ctx, db, lex, "en", maintenanceSource(0, a.generate, dayClock(5))); err != nil {
		t.Fatal(err)
	}
	if n, err := learner.Unread(ctx, db, "en"); err != nil || n != 3 {
		t.Fatalf("backfill stock=%d %v", n, err)
	}
	if a.productions != 4 || a.reviews != 4 {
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
	source := maintenanceSource(0, generate, func() time.Time { return now })
	if err := dailyPass(ctx, db, lex, "en", source); !errors.Is(err, errIncomplete) {
		t.Fatal(err)
	}
	for day, want := range map[int]int{0: 1, 1: 0} {
		n, err := publication.DailyCallsForDay(ctx, db, "en", testDay(day).Format(time.DateOnly))
		if err != nil || n != want {
			t.Fatalf("day %d calls=%d want=%d: %v", day, n, want, err)
		}
	}
	if a.productions != 1 || a.reviews != 0 {
		t.Fatalf("crossed midnight: %+v", a)
	}
}
