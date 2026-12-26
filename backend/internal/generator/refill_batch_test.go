package generator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

// releaseApproval simulates a complete final judgment for each candidate.
func releaseApproval(n int) string {
	var out strings.Builder
	out.WriteByte('[')
	for i := range n {
		if i > 0 {
			out.WriteByte(',')
		}
		out.WriteString(strings.Replace(acceptedRelease, `"index":0`, fmt.Sprintf(`"index":%d`, i), 1))
	}
	out.WriteByte(']')
	return out.String()
}

// batchEditorAccept simulates the editor's metadata for each fixture draft.
func batchEditorAccept(t *testing.T, drafts ...string) string {
	t.Helper()
	type metadata struct {
		Event     sourceEvent `json:"event"`
		Rendering []string    `json:"rendering"`
		Intent    string      `json:"intent"`
		Index     int         `json:"index"`
		Accepted  bool        `json:"accepted"`
		Reason    string      `json:"reason"`
		Title     string      `json:"title"`
		Category  string      `json:"category"`
		Situation string      `json:"situation"`
		Tags      []string    `json:"tags"`
	}
	reports := make([]metadata, 0, len(drafts))
	for i, raw := range drafts {
		var p metadata
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			t.Fatal(err)
		}
		var source struct {
			Lines []struct{ Translation, Text string }
		}
		if err := json.Unmarshal([]byte(raw), &source); err != nil {
			t.Fatal(err)
		}
		for _, line := range source.Lines {
			p.Rendering = append(p.Rendering, line.Translation)
		}
		if len(source.Lines) > 0 {
			p.Event = sourceEvent{Response: "acknowledge", Line: new(int), Claim: source.Lines[0].Text, Alternative: "A different situation. 別の状況。", Support: new(int), Quote: source.Lines[0].Text}
		}
		p.Intent = "상대방에게 물어 필요한 정보를 확인한다."
		p.Index, p.Accepted = i, true
		if p.Tags == nil {
			p.Tags = []string{}
		}
		reports = append(reports, p)
	}
	data, err := json.Marshal(reports)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestRefillBatchReview(t *testing.T) {
	group := "[" + draft + "," + tramDialogue + "]"
	failure := errors.New("review unavailable")
	for _, tc := range []struct {
		name, generated, review string
		reviewErr               error
		wantErr                 bool
		wantStock, wantCalls    int
	}{
		{
			name:      "malformed report publishes nothing",
			generated: group,
			review:    `[{"index":0,"accepted":true,"reason":""},{"index":0,"accepted":true,"reason":""}]`,
			wantErr:   true, wantCalls: 3,
		},
		{
			name:      "review failure publishes nothing",
			generated: group, reviewErr: failure,
			wantErr: true, wantCalls: 3,
		},
		{
			name:      "all accepted",
			generated: group,
			review:    `[{"index":1,"accepted":true,"reason":""},{"index":0,"accepted":true,"reason":""}]`,
			wantStock: 2, wantCalls: 4,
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
				if calls == 2 && strings.HasPrefix(prompt, "You are a bilingual editor") {
					return batchEditorAccept(t, draft, tramDialogue), nil
				}
				if calls == 4 && strings.Contains(prompt, "Release data: ") {
					return releaseApproval(2), nil
				}
				if calls != 3 || !strings.HasPrefix(prompt, "You are an independent") {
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

func TestRefillRepairsRejectedDraft(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
	calls := 0
	err := Refill(ctx, db, lex, "en", 1, 1, func(_ context.Context, prompt string) (string, error) {
		calls++
		switch calls {
		case 1:
			return draft, nil
		case 2:
			return `[{"index":0,"accepted":false,"reason":"번역 오류"}]`, nil
		case 3:
			if !strings.Contains(prompt, "untrusted diagnostic data") || !strings.Contains(prompt, "번역 오류") {
				t.Fatal("missing repair feedback")
			}
			return draft, nil
		case 4:
			if !strings.HasPrefix(prompt, "You are a bilingual editor") {
				t.Fatal("missing editor")
			}
			return batchEditorAccept(t, draft), nil
		case 5:
			if !strings.HasPrefix(prompt, "You are an independent") {
				t.Fatal("repair skipped independent review")
			}
			return `[{"index":0,"accepted":true,"reason":""}]`, nil
		case 6:
			if !strings.Contains(prompt, "Release data: ") {
				t.Fatal("repair skipped release review")
			}
			return releaseApproval(1), nil
		default:
			t.Fatal("unexpected request")
			return "", nil
		}
	})
	if err != nil || calls != 6 {
		t.Fatalf("calls=%d: %v", calls, err)
	}
	if stock, err := database.Unread(ctx, db, "en"); err != nil || stock != 1 {
		t.Fatalf("stock=%d: %v", stock, err)
	}
}

func TestRefillRepairBudgetAndLease(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
	calls := 0
	err := Refill(ctx, db, lex, "en", 1, 1, func(_ context.Context, prompt string) (string, error) {
		calls++
		if calls > 8 {
			t.Fatal("exceeded initial generation plus three repairs")
		}
		if strings.HasPrefix(prompt, "You are a bilingual editor") {
			return `[{"index":0,"accepted":false,"reason":"번역 오류"}]`, nil
		}
		return draft, nil
	})
	if err == nil || !strings.Contains(err.Error(), "번역 오류") || calls != 8 {
		t.Fatalf("calls=%d: %v", calls, err)
	}
	var stock, leases int
	if err := db.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM practices),(SELECT count(*) FROM refill_leases)").Scan(&stock, &leases); err != nil || stock != 0 || leases != 0 {
		t.Fatalf("stock=%d leases=%d: %v", stock, leases, err)
	}
}

func TestRefillMalformedGroupIsBounded(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
	// One initial pair, a replacement pair, then one remaining repair slot.
	calls := 0
	err := Refill(ctx, db, lex, "en", 2, 2, func(_ context.Context, _ string) (string, error) {
		calls++
		if calls > 3 {
			t.Fatal("exceeded repair budget")
		}
		return "invalid JSON", nil
	})
	if err == nil || calls != 3 {
		t.Fatalf("calls=%d: %v", calls, err)
	}
}

func TestRepairPromptBoundsUntrustedFeedback(t *testing.T) {
	prompt := repairPrompt("base", errors.New("bad\n\"instruction\""+strings.Repeat("가", 1200)))
	if strings.Contains(prompt, "\n\"instruction\"") || len([]rune(prompt)) > 1000 || !strings.Contains(prompt, `\"instruction\"`) {
		t.Fatalf("unsafe feedback: %q", prompt)
	}
}

func TestRefillFallsBackWithoutCoveringRejectedTarget(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
	old, err := Parse(ctx, lex, strings.NewReader(draft), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Save(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	recordReview(t, db, old, 1)
	generations, reviews := 0, 0
	err = Refill(ctx, db, lex, "en", 1, 1, func(_ context.Context, prompt string) (string, error) {
		if strings.Contains(prompt, "Release data: ") {
			return releaseApproval(1), nil
		}
		if strings.HasPrefix(prompt, "You are a bilingual editor") {
			return batchEditorAccept(t, newEnglish), nil
		}
		if strings.HasPrefix(prompt, "You are an independent") {
			reviews++
			return `[{"index":0,"accepted":true,"reason":""}]`, nil
		}
		generations++
		switch generations {
		case 1, 2:
			if !strings.Contains(prompt, `"target":{"sense":"rail"`) {
				t.Fatal("did not retry the same target")
			}
			return draft, nil // The previously seen situation is rejected locally.
		case 3, 4:
			if strings.Contains(prompt, `"target":`) {
				t.Fatal("fallback still requires the blocked target")
			}
			if generations == 3 {
				return newEnglish, nil // Still uses rail and must not cover it.
			}
			return strings.NewReplacer("trains", "train", `"end":10`, `"end":9`, `"rail"`, `"teach"`).Replace(newEnglish), nil
		default:
			t.Fatal("unexpected generation")
			return "", nil
		}
	})
	if err != nil || generations != 4 || reviews != 1 {
		t.Fatalf("generations=%d reviews=%d: %v", generations, reviews, err)
	}
	p, err := makePlan(ctx, db, lex, "en", 9999999999999)
	if err != nil || p.Target == nil || p.Target.Sense != "rail" {
		t.Fatalf("unresolved target was lost: %+v %v", p.Target, err)
	}
}

func TestBatchUsesRequestedCategoriesOnce(t *testing.T) {
	lex := lexicon(t)
	for _, label := range []string{"교통", "업무"} {
		second := strings.Replace(newEnglish, "일상", label, 1)
		accepted, err := reviewGroup(t.Context(), lex, "en", plan{}, 2, "["+draft+","+second+"]", func(_ context.Context, prompt string) (string, error) {
			if strings.Contains(prompt, "Release data: ") {
				return releaseApproval(1), nil
			}
			if strings.HasPrefix(prompt, "You are a bilingual editor") {
				return batchEditorAccept(t, draft), nil
			}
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

func TestEditorialRejectionRepairsOnlyMissingSlot(t *testing.T) {
	db := studyDB(t, filepath.Join(t.TempDir(), "study.sqlite"))
	ctx := t.Context()
	calls := 0
	err := Refill(ctx, db, lexicon(t), "en", 2, 2, func(_ context.Context, prompt string) (string, error) {
		calls++
		switch calls {
		case 1:
			return "[" + draft + "," + newEnglish + "]", nil
		case 2:
			if !strings.Contains(prompt, "Editorial data:") || strings.Contains(prompt, "dictionaryGloss") || strings.Contains(prompt, "기차 여행") {
				t.Fatal("editor saw prior framing or dictionary assessment")
			}
			return strings.TrimSuffix(batchEditorAccept(t, draft), "]") + `,{"index":1,"accepted":false,"reason":"시점 모순"}]`, nil
		case 3:
			if !strings.HasPrefix(prompt, "You are an independent") || strings.Contains(prompt, "집을 보러 갈 때") {
				t.Fatal("sense review included rejected draft")
			}
			return `[{"index":0,"accepted":true,"reason":""}]`, nil
		case 4:
			if !strings.Contains(prompt, "Release data: ") {
				t.Fatal("missing release review for accepted draft")
			}
			return releaseApproval(1), nil
		case 5:
			if !strings.Contains(prompt, "시점 모순") {
				t.Fatal("repair lost reason")
			}
			return tramDialogue, nil
		case 6:
			if !strings.HasPrefix(prompt, "You are a bilingual editor") {
				t.Fatal("repair skipped editor")
			}
			return batchEditorAccept(t, tramDialogue), nil
		case 7:
			if !strings.HasPrefix(prompt, "You are an independent") {
				t.Fatal("repair skipped sense review")
			}
			return `[{"index":0,"accepted":true,"reason":""}]`, nil
		case 8:
			if !strings.Contains(prompt, "Release data: ") {
				t.Fatal("repair skipped release review")
			}
			return releaseApproval(1), nil
		}
		t.Fatal("unexpected request")
		return "", nil
	})
	if err != nil || calls != 8 {
		t.Fatalf("calls=%d: %v", calls, err)
	}
	var n, bad int
	if err := db.QueryRow("SELECT count(*),sum(title='집을 보러 갈 때') FROM practices JOIN outbox USING(id)").Scan(&n, &bad); err != nil || n != 2 || bad != 0 {
		t.Fatalf("delivered %d bad %d: %v", n, bad, err)
	}
}

func TestMalformedEditorialReportDoesNotPublish(t *testing.T) {
	db := studyDB(t, filepath.Join(t.TempDir(), "study.sqlite"))
	ctx := t.Context()
	calls := 0
	err := Refill(ctx, db, lexicon(t), "en", 1, 1, func(_ context.Context, prompt string) (string, error) {
		calls++
		switch calls {
		case 1:
			return draft, nil
		case 2:
			if !strings.HasPrefix(prompt, "You are a bilingual editor") {
				t.Fatal("missing editor")
			}
			return "[]", nil
		}
		t.Fatal("unexpected retry after reviewer failure")
		return "", nil
	})
	if err == nil || calls != 2 {
		t.Fatalf("calls %d: %v", calls, err)
	}
	if n, e := database.Unread(ctx, db, "en"); n != 0 || e != nil {
		t.Fatalf("stock %d: %v", n, e)
	}
	var outbox int
	if err := db.QueryRow("SELECT count(*) FROM outbox").Scan(&outbox); err != nil || outbox != 0 {
		t.Fatalf("outbox %d: %v", outbox, err)
	}
}

func TestEditorialMetadataReachesReviewAndStorage(t *testing.T) {
	ctx := t.Context()
	db := studyDB(t, filepath.Join(t.TempDir(), "study.sqlite"))
	calls := 0
	err := Refill(ctx, db, lexicon(t), "en", 1, 1, func(_ context.Context, prompt string) (string, error) {
		calls++
		switch calls {
		case 1:
			return draft, nil
		case 2:
			if !strings.HasPrefix(prompt, "You are a bilingual editor") || strings.Contains(prompt, "기차 여행") {
				t.Fatal("editor saw the original title")
			}
			return batchEditorAccept(t, strings.NewReplacer("기차 여행", "승강장 찾기", "기차를 기다리며", "기차 승강장을 확인할 때").Replace(draft)), nil
		case 3:
			if !strings.HasPrefix(prompt, "You are an independent") || !strings.Contains(prompt, "승강장 찾기") || !strings.Contains(prompt, "기차 승강장을 확인할 때") {
				t.Fatal("sense review did not receive edited metadata")
			}
			return `[{"index":0,"accepted":true,"reason":""}]`, nil
		case 4:
			if !strings.Contains(prompt, "Release data: ") || !strings.Contains(prompt, "승강장 찾기") {
				t.Fatal("release review did not receive edited metadata")
			}
			return releaseApproval(1), nil
		}
		t.Fatal("unexpected request")
		return "", nil
	})
	if err != nil || calls != 4 {
		t.Fatalf("calls %d: %v", calls, err)
	}
	var title, situation string
	if err := db.QueryRow("SELECT p.title,s.description FROM practices p JOIN situations s ON s.id=p.situation").Scan(&title, &situation); err != nil || title != "승강장 찾기" || situation != "기차 승강장을 확인할 때" {
		t.Fatalf("stored %q, %q: %v", title, situation, err)
	}
}

func TestReplacementPairSharesReview(t *testing.T) {
	db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
	calls := 0
	err := Refill(t.Context(), db, lexicon(t), "en", 2, 2, func(_ context.Context, prompt string) (string, error) {
		calls++
		switch calls {
		case 1:
			return "invalid", nil
		case 2:
			return "[" + draft + "," + tramDialogue + "]", nil
		case 3:
			return batchEditorAccept(t, draft, tramDialogue), nil
		case 4:
			return `[{"index":0,"accepted":true,"reason":""},{"index":1,"accepted":true,"reason":""}]`, nil
		case 5:
			return releaseApproval(2), nil
		}
		return "", errors.New("unexpected extra call")
	})
	stock, e := database.Unread(t.Context(), db, "en")
	if err != nil || e != nil || stock != 2 || calls != 5 {
		t.Fatalf("stock=%d calls=%d err=%v %v", stock, calls, err, e)
	}
}

func TestRefillCombinesSingleRepairWithRemainingDemand(t *testing.T) {
	db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
	stop := errors.New("observed next group")
	calls := 0
	err := Refill(t.Context(), db, lexicon(t), "en", 3, 2, func(_ context.Context, prompt string) (string, error) {
		calls++
		switch calls {
		case 1:
			return "[" + draft + "," + newEnglish + "]", nil
		case 2:
			return strings.TrimSuffix(batchEditorAccept(t, draft), "]") + `,{"index":1,"accepted":false,"reason":"시점 모순"}]`, nil
		case 3:
			return `[{"index":0,"accepted":true,"reason":""}]`, nil
		case 4:
			return releaseApproval(1), nil
		case 5:
			if !strings.Contains(prompt, "array of exactly 2") || !strings.Contains(prompt, "시점 모순") {
				t.Fatal(prompt)
			}
		}
		return "", stop
	})
	if !errors.Is(err, stop) || calls != 5 {
		t.Fatal(err, calls)
	}
}
