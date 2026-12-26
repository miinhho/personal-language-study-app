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

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

var serverNumber = regexp.MustCompile(`(?:reference number is |案内番号は)([0-9]+)`)

// serverAdapter supplies one production response and one independent review per
// lesson. Its dictionary entries are provided by soakLexicon.
type serverAdapter struct {
	mu                                      sync.Mutex
	lang                                    string
	serial, productions, reviews, revisions int
	day                                     int
	outage, failReview, rejectSometimes     bool
}

func (a *serverAdapter) generate(ctx context.Context, prompt string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if a.outage {
		return "", errors.New("simulated adapter outage")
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
		if data.Feedback != "" {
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
					return `{"decision":"revise","feedback":"대화의 목적을 더 분명히 하세요."}`, nil
				}
			}
		}
		return `{"decision":"approve","feedback":""}`, nil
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

func TestTargetUsesProductionPipelineWithoutDailyBudget(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	lex, err := database.OpenLexicon(ctx, soakLexicon(t))
	if err != nil {
		t.Fatal(err)
	}
	defer lex.Close()
	a := &serverAdapter{lang: "en"}
	if err := targetStock(ctx, db, lex, "en", 1, 1, a.generate); err != nil {
		t.Fatal(err)
	}
	if a.productions != 1 || a.reviews != 1 {
		t.Fatalf("production=%d review=%d", a.productions, a.reviews)
	}
	if n, err := database.DailyCalls(ctx, db, "en"); err != nil || n != 0 {
		t.Fatalf("budget=%d err=%v", n, err)
	}
}

func TestMaintenanceBudgetAcrossRestart(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "study.sqlite")
	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	lex := soakLexicon(t)
	a := &serverAdapter{lang: "en", failReview: true}
	source := maintenanceSource(ctx, db, "en", 2, a.generate)
	if err := maintenancePass(ctx, db, lex, "en", 1, 0, 1, source); err == nil {
		t.Fatal("expected interrupted review")
	}
	if n, err := database.DailyCalls(ctx, db, "en"); err != nil || n != 2 {
		t.Fatalf("calls=%d err=%v", n, err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	source = maintenanceSource(ctx, db, "en", 2, a.generate)
	if err := maintenancePass(ctx, db, lex, "en", 1, 0, 1, source); !errors.Is(err, errDailyCalls) {
		t.Fatalf("same day: %v", err)
	}
	if _, err := db.ExecContext(ctx, "DELETE FROM daily_call_budget WHERE lang='en'"); err != nil {
		t.Fatal(err)
	}
	if err := maintenancePass(ctx, db, lex, "en", 1, 0, 1, source); err != nil {
		t.Fatal(err)
	}
	if n, err := database.Unread(ctx, db, "en"); err != nil || n != 1 {
		t.Fatalf("stock=%d err=%v", n, err)
	}
	// The saved draft survives the failed review, so only the review is retried.
	if n, err := database.DailyCalls(ctx, db, "en"); err != nil || n != 1 {
		t.Fatalf("new day calls=%d err=%v", n, err)
	}
}
