package generator

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

func TestRefillBatchReview(t *testing.T) {
	const group = "[" + draft + "," + newEnglish + "]"
	failure := errors.New("review unavailable")
	for _, tc := range []struct {
		name, generated, review string
		reviewErr               error
		wantErr                 bool
		wantStock, wantCalls    int
	}{
		{
			name:      "partial review publishes accepted draft and stops",
			generated: group,
			review:    `[{"index":1,"accepted":false,"reason":"상황이 부자연스럽습니다."},{"index":0,"accepted":true,"reason":""}]`,
			wantErr:   true, wantStock: 1, wantCalls: 2,
		},
		{
			name:      "invalid draft does not block review of valid draft",
			generated: "[" + draft + "," + strings.Replace(newEnglish, `"lang":"en"`, `"lang":"ja"`, 1) + "]",
			review:    `[{"index":0,"accepted":true,"reason":""}]`,
			wantErr:   true, wantStock: 1, wantCalls: 2,
		},
		{
			name:      "malformed report publishes nothing",
			generated: group,
			review:    `[{"index":0,"accepted":true,"reason":""},{"index":0,"accepted":true,"reason":""}]`,
			wantErr:   true, wantCalls: 2,
		},
		{
			name:      "review failure publishes nothing",
			generated: group, reviewErr: failure,
			wantErr: true, wantCalls: 2,
		},
		{
			name:      "wrong group size publishes nothing",
			generated: "[" + draft + "]",
			wantErr:   true, wantCalls: 1,
		},
		{
			name:      "all accepted",
			generated: group,
			review:    `[{"index":1,"accepted":true,"reason":""},{"index":0,"accepted":true,"reason":""}]`,
			wantStock: 2, wantCalls: 2,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, lex := t.Context(), lexicon(t)
			db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
			calls := 0
			err := Refill(ctx, db, lex, "en", 2, 2, func(_ context.Context, prompt string) (string, error) {
				calls++
				if calls == 1 {
					if strings.HasPrefix(prompt, "You are an independent") {
						t.Fatal("review preceded generation")
					}
					return tc.generated, nil
				}
				if calls != 2 || !strings.HasPrefix(prompt, "You are an independent") {
					t.Fatal("unexpected generation or review")
				}
				return tc.review, tc.reviewErr
			})
			if (err != nil) != tc.wantErr || calls != tc.wantCalls {
				t.Fatalf("error=%v, calls=%d", err, calls)
			}
			if tc.reviewErr != nil && !errors.Is(err, tc.reviewErr) {
				t.Fatalf("lost review error: %v", err)
			}
			stock, err := database.Unread(ctx, db, "en")
			if err != nil || stock != tc.wantStock {
				t.Fatalf("stock=%d: %v", stock, err)
			}
			var outbox, leases int
			err = db.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM outbox),(SELECT count(*) FROM refill_leases)").Scan(&outbox, &leases)
			if err != nil || outbox != tc.wantStock || leases != 0 {
				t.Fatalf("outbox=%d leases=%d: %v", outbox, leases, err)
			}
			if tc.wantStock == 1 {
				var title string
				if err := db.QueryRowContext(ctx, "SELECT title FROM practices").Scan(&title); err != nil || title != "기차 여행" {
					t.Fatalf("wrong accepted draft %q: %v", title, err)
				}
			}
		})
	}
}

func TestRefillBatchStopsAfterRejection(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
	calls := 0
	err := Refill(ctx, db, lex, "en", 4, 2, func(_ context.Context, prompt string) (string, error) {
		calls++
		switch calls {
		case 1:
			return "[" + draft + "," + newEnglish + "]", nil
		case 2:
			return `[{"index":0,"accepted":false,"reason":"번역 오류"},{"index":1,"accepted":true,"reason":""}]`, nil
		default:
			t.Fatal("requested another group after rejection")
			return "", nil
		}
	})
	if err == nil || !strings.Contains(err.Error(), "번역 오류") || calls != 2 {
		t.Fatalf("calls=%d: %v", calls, err)
	}
	if stock, err := database.Unread(ctx, db, "en"); err != nil || stock != 1 {
		t.Fatalf("stock=%d: %v", stock, err)
	}
}

func TestBatchUsesRequestedCategoriesOnce(t *testing.T) {
	lex := lexicon(t)
	for _, label := range []string{"교통", "업무"} {
		second := strings.Replace(newEnglish, "일상", label, 1)
		accepted, err := reviewGroup(t.Context(), lex, "en", plan{}, 2, "["+draft+","+second+"]", func(_ context.Context, prompt string) (string, error) {
			if strings.Contains(prompt, "집을 보러") {
				t.Fatal("invalid category reached reviewer")
			}
			return `[{"index":0,"accepted":true,"reason":""}]`, nil
		})
		if len(accepted) != 1 || err == nil || !strings.Contains(err.Error(), "category") {
			t.Fatalf("label %s: %d accepted, %v", label, len(accepted), err)
		}
	}
}

func TestCategoryPriority(t *testing.T) {
	p := plan{Interest: "업무", UnreadByCategory: map[string]int{"일상": 1}}
	labels := p.labels(2)
	if labels[0] != "업무" || labels[1] != "교통" {
		t.Fatal(labels)
	}
	p.UnreadByCategory["업무"] = 2
	if got := p.labels(2); got[0] != "교통" || got[1] != "여행·숙박" {
		t.Fatal(got)
	}
}
