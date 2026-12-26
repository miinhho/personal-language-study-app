package generator

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/studytools"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

const newEnglish = `{"lang":"en","title":"집을 보러 갈 때","category":"일상","situation":"부동산에서 집 근처 소음을 물을 때","lines":[
    {"text":"Is this apartment quiet?","translation":"이 집 조용해요?","mine":false,"uses":[]},
    {"text":"The trains can be loud.","translation":"기차 소리는 좀 클 수 있어요.","mine":true,"uses":[{"start":4,"end":10,"surface":"trains","lemma":"train","sense":"rail","meaning":"기차"}]},
    {"text":"Even at night?","translation":"밤에도요?","mine":false,"uses":[]},
    {"text":"Only during the day.","translation":"낮에만요.","mine":true,"uses":[]}]}`

const newJapanese = `{"lang":"ja","title":"보고서 마감","category":"업무","situation":"동료가 보고서 마감 시각을 확인할 때","lines":[
    {"text":"今日中に出せそうですか？","reading":"きょうじゅうにだせそうですか？","translation":"오늘 안에 낼 수 있을 것 같아요?","mine":false,"uses":[]},
    {"text":"間に合います。","reading":"まにあいます。","translation":"시간에 맞출 수 있어요.","mine":true,"uses":[{"start":0,"end":6,"surface":"間に合います","lemma":"間に合う","sense":"ja:arrive","meaning":"제시간에 맞추다"}]},
    {"text":"何時ごろですか？","reading":"なんじごろですか？","translation":"몇 시쯤이에요?","mine":false,"uses":[]},
    {"text":"三時です。","reading":"さんじです。","translation":"세 시예요.","mine":true,"uses":[]}]}`

func recordReview(t *testing.T, db *sql.DB, p wire.Practice, rating int) {
	t.Helper()
	memory := wire.Memory{WordID: "private-word", Direction: "recognition", Algorithm: "FSRS-6", Parameters: "default-v1"}
	opened, graded := int64(1), int64(3)
	grade := memory
	grade.LastReview, grade.Due, grade.Rating, grade.Stability, grade.Difficulty = &graded, 9999999999999, rating, 1, 4
	// Deliver the assessment before the collection, then replay the collection.
	collect := wire.Event{ID: "collect", Kind: "collect", PracticeID: p.ID, At: 2, WordID: memory.WordID, Memory: &memory,
		Source: &wire.Source{PracticeID: p.ID, Usage: p.Lines[0].Uses[0]}}
	for _, event := range []wire.Event{
		{ID: "grade", Kind: "grade", At: graded, WordID: grade.WordID, Memory: &grade, Rating: rating, Direction: grade.Direction, Algorithm: grade.Algorithm, Parameters: grade.Parameters},
		collect, collect,
		{ID: "open", Kind: "open", At: opened, PracticeID: p.ID, Progress: &wire.Progress{PracticeID: p.ID, FirstAt: &opened, LastAt: &opened}},
	} {
		event.Day, event.Lang = "1970-01-01", p.Lang
		raw, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		if err := database.StoreEvent(t.Context(), db, event.ID, string(raw)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRefillRequiresANewContextForTheAssessedSense(t *testing.T) {
	ja, err := os.ReadFile("../../../contracts/practice-ja.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		lang, source, next, scene, wrong string
		rating                           int
	}{
		{"en", draft, newEnglish, "부동산에서 집 근처 소음을 물을 때", "teach", 1},
		{"ja", string(ja), newJapanese, "동료가 보고서 마감 시각을 확인할 때", "ja:suffice", 2},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			ctx, lex := t.Context(), lexicon(t)
			db := studyDB(t, filepath.Join(t.TempDir(), "history.sqlite"))
			old, err := Parse(ctx, lex, strings.NewReader(tc.source), "")
			if err != nil {
				t.Fatal(err)
			}
			if err := database.Save(ctx, db, old); err != nil {
				t.Fatal(err)
			}
			recordReview(t, db, old, tc.rating)
			sense := old.Lines[0].Uses[0].Sense
			run := func(answer string) error {
				t.Helper()
				return refillFixture(ctx, db, lex, tc.lang, 1, func(_ context.Context, prompt string) (string, error) {
					if !strings.Contains(prompt, `"sense":"`+sense+`"`) || !strings.Contains(prompt, old.Situation) ||
						strings.Contains(prompt, "private-word") || strings.Contains(prompt, old.Lines[0].Text) {
						t.Fatalf("unexpected context %s", prompt)
					}
					return answer, nil
				})
			}
			wrong := strings.Replace(tc.next, sense, tc.wrong, 1)
			if tc.lang == "en" {
				// Both dictionary meanings legitimately allow the surface train.
				wrong = strings.NewReplacer("trains", "train", `"end":10`, `"end":9`).Replace(wrong)
			}
			repeated := strings.Replace(tc.next, tc.scene, strings.ReplaceAll(old.Situation, " ", "")+"!", 1)
			for answer, want := range map[string]string{wrong: "missing required review sense", repeated: "repeated situation"} {
				request, err := makePlan(ctx, db, lex, tc.lang, 4)
				if err != nil {
					t.Fatal(err)
				}
				_, err = reviewGroup(ctx, lex, tc.lang, request, 1, answer, func(context.Context, string) (string, error) {
					t.Fatal("wrong target should fail before reviewer")
					return "", nil
				})
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("wanted %q, got %v", want, err)
				}
				var practices, queued, leases int
				err = db.QueryRow("SELECT (SELECT count(*) FROM practices),(SELECT count(*) FROM outbox),(SELECT count(*) FROM refill_leases)").Scan(&practices, &queued, &leases)
				if err != nil || practices != 1 || queued != 1 || leases != 0 {
					t.Fatalf("after rejection: %d practices, %d queued, %d leases, %v", practices, queued, leases, err)
				}
			}
			if err := run(tc.next); err != nil {
				t.Fatal(err)
			}
			var payload []byte
			if err := db.QueryRow("SELECT payload FROM outbox WHERE id<>?", old.ID).Scan(&payload); err != nil {
				t.Fatal(err)
			}
			var saved wire.Practice
			if err := json.Unmarshal(payload, &saved); err != nil {
				t.Fatal(err)
			}
			if saved.Situation != tc.scene || saved.Lines[1].Uses[0].Sense != sense {
				t.Fatalf("wrong review %s", payload)
			}
			p, err := makePlan(ctx, db, lex, tc.lang, 4)
			if err != nil || p.Target != nil {
				t.Fatalf("already covered: %+v %v", p.Target, err)
			}
		})
	}
}

func TestColdStartAndRepeatedStock(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	db := studyDB(t, filepath.Join(t.TempDir(), "history.sqlite"))
	err := refillFixture(ctx, db, lex, "en", 1, func(_ context.Context, prompt string) (string, error) {
		if !strings.HasSuffix(prompt, "{}") {
			t.Fatalf("unexpected profile on cold start: %s", prompt)
		}
		return newEnglish, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var payload []byte
	if err := db.QueryRow("SELECT payload FROM outbox").Scan(&payload); err != nil {
		t.Fatal(err)
	}
	var old wire.Practice
	if err := json.Unmarshal(payload, &old); err != nil {
		t.Fatal(err)
	}
	// Change the category and punctuation but keep the actual scene.
	same, err := Parse(ctx, lex, strings.NewReader(strings.Replace(draft, "기차를 기다리며", old.Situation+"!", 1)), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Save(ctx, db, same); err != nil {
		t.Fatal(err)
	}
	recordReview(t, db, same, 1)
	p, err := makePlan(ctx, db, lex, "en", 4)
	if err != nil || p.Target == nil || p.Target.Sense != "rail" {
		t.Fatalf("same scene suppressed review: %+v %v", p.Target, err)
	}
	count, exists := p.UnreadByCategory["교통"]
	if !exists || count != 0 || p.UnreadByCategory["일상"] != 1 || len(p.UnreadByCategory) != 2 {
		t.Fatalf("opened and waiting stock: %v", p.UnreadByCategory)
	}
	other, err := makePlan(ctx, db, lex, "ja", 4)
	if err != nil || len(other.UnreadByCategory) != 0 {
		t.Fatalf("cross-language stock: %v %v", other, err)
	}
}

// Exercise the same reviewed dialogue pairs against the pinned dictionary.
// An in-memory alias in lexicon(t) alone cannot prove that mobile collections
// can be reused in a naturally inflected sentence after rebuilding the graph.
func TestReviewWithPublishedDictionary(t *testing.T) {
	path := os.Getenv("STUDY_LOOKUP_DB")
	if path == "" {
		t.Skip("requires the built study dictionary")
	}
	ctx := t.Context()
	lex, err := database.OpenLexicon(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer lex.Close()
	ja, err := os.ReadFile("../../../contracts/practice-ja.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ lang, source, next, key, id string }{
		{"en", draft, newEnglish, "rail", "en-b7d22e9d5bfec7315b5381a3"},
		{"ja", string(ja), newJapanese, "ja:arrive", "ja-08f2ede9c8dd6386049733a6"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			resolve := strings.NewReplacer(tc.key, tc.id, "ja:hurry", "ja-dd9b4640060b262d53300ecd")
			db := studyDB(t, filepath.Join(t.TempDir(), "practice.sqlite"))
			first, err := Parse(ctx, lex, strings.NewReader(resolve.Replace(tc.source)), "")
			if err != nil {
				t.Fatal(err)
			}
			if err := database.Save(ctx, db, first); err != nil {
				t.Fatal(err)
			}
			recordReview(t, db, first, 1)
			err = refillFixture(ctx, db, lex, tc.lang, 1, func(ctx context.Context, prompt string) (string, error) {
				if !strings.Contains(prompt, tc.id) || !strings.Contains(prompt, first.Situation) {
					t.Fatalf("missing target or previous context in %s", prompt)
				}
				hints, err := studytools.Suggestions(ctx, lex, studytools.SituationQuery{Lang: tc.lang, Sense: tc.id})
				if err != nil || hints.Target.ID != tc.id || hints.PartOfSpeech == "" || len(hints.Neighbors) != 5 {
					t.Fatalf("incomplete sense context: %+v %v", hints, err)
				}
				return resolve.Replace(tc.next), nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if n, err := database.Unread(ctx, db, tc.lang); err != nil || n != 1 {
				t.Fatalf("review not stocked: %d %v", n, err)
			}
		})
	}
}

func TestPartnerOnlyUsageDoesNotCoverLearnerReview(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	db := studyDB(t, filepath.Join(t.TempDir(), "stock.db"))
	save := func(raw string) wire.Practice {
		p, err := Parse(ctx, lex, strings.NewReader(raw), "en")
		if err != nil {
			t.Fatal(err)
		}
		if err := database.Save(ctx, db, p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	old := save(draft)
	recordReview(t, db, old, 1)
	// A fresh dialogue provides the right sense, but only the partner says it.
	partner := save(strings.NewReplacer(`"mine":false`, `"mine":true`, `"mine":true`, `"mine":false`).Replace(newEnglish))
	p, err := planForPriorityRefill(ctx, db, lex, "en", 4, nil)
	if err != nil || p.Target == nil || p.Target.Sense != "rail" {
		t.Fatal(p.Target, err)
	}
	if p.validate(partner) == nil {
		t.Fatal("partner response satisfied learner speaking target")
	}
	learner := save(strings.NewReplacer("부동산에서 집 근처 소음을 물을 때", "열차 소음에 대해 의견을 말한다", "The trains can be loud.", "The trains sound loud.", "기차 소리는 좀 클 수 있어요.", "기차 소리가 커요.").Replace(newEnglish))
	if err := p.validate(learner); err != nil {
		t.Fatal(err)
	}
	after, err := planForPriorityRefill(ctx, db, lex, "en", 4, nil)
	if err != nil || after.Target != nil {
		t.Fatal("repeated covered target", after.Target, err)
	}
}
