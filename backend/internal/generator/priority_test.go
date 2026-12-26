package generator

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

func priorityStudyDB(t *testing.T) *sql.DB {
	t.Helper()
	db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
	if _, err := db.Exec(`INSERT INTO situations VALUES(1,'교통','역에서'),(2,'일상','집에서');
        INSERT INTO practices VALUES('old','en','기차',1,1,'old'),('stock','en','집',2,2,'stock');
        INSERT INTO utterances VALUES('old',0,1,'train','기차','');
        INSERT INTO usages VALUES('old',0,0,5,'train','train','rail','기차');
        INSERT INTO events VALUES
          ('open','{"kind":"open","lang":"en","practiceId":"old","at":1,"progress":{"line":0}}',1),
          ('collect','{"kind":"collect","lang":"en","practiceId":"old","wordId":"w","at":2,"source":{"line":0,"usage":{"sense":"rail","lemma":"train"}}}',2),
          ('grade','{"kind":"grade","lang":"en","wordId":"w","at":3,"rating":1,"memory":{"due":9999999999999}}',3);`); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestPriorityRefillPublishesOneSlotAndDoesNotRepeatCoveredTarget(t *testing.T) {
	t.Setenv("STUDY_SCENE_PYTHON", "")
	ctx, lex := t.Context(), lexicon(t)
	db := priorityStudyDB(t)
	learnerDraft := strings.NewReplacer(`"mine":false`, `"mine":"swap"`, `"mine":true`, `"mine":false`).Replace(draft)
	learnerDraft = strings.ReplaceAll(learnerDraft, `"mine":"swap"`, `"mine":true`)
	var calls atomic.Int32
	s := StockSource{Planned: true, Request: func(_ context.Context, prompt string) (string, error) {
		calls.Add(1)
		switch {
		case strings.HasPrefix(prompt, "Plan "):
			return sceneTestJSON(t, testSceneBrief("교통", "rail")), nil
		case strings.Contains(prompt, "Editorial data:"):
			return batchEditorAccept(t, learnerDraft), nil
		case strings.Contains(prompt, "Review data:"):
			return `[{"index":0,"accepted":true,"reason":""}]`, nil
		case strings.Contains(prompt, "Release data:"):
			return releaseApproval(1), nil
		case strings.Contains(prompt, "Writing data:"):
			return plannedLines(t, learnerDraft), nil
		default:
			return "", errors.New("unexpected prompt")
		}
	}}
	if err := s.RefillPriority(ctx, db, lex, "en", 4); err != nil {
		t.Fatal(err)
	}
	if n, err := database.Unread(ctx, db, "en"); err != nil || n != 2 {
		t.Fatalf("stock=%d err=%v", n, err)
	}
	before := calls.Load()
	if before != 5 {
		t.Fatalf("expected one planned dialogue, got %d calls", before)
	}
	if err := s.RefillPriority(ctx, db, lex, "en", 4); err != nil || calls.Load() != before {
		t.Fatalf("covered target repeated: calls=%d err=%v", calls.Load(), err)
	}
}

func TestPriorityCategoryFollowsDialogueThroughReleaseAndPublication(t *testing.T) {
	t.Setenv("STUDY_SCENE_PYTHON", "")
	ctx, lex := t.Context(), lexicon(t)
	db := priorityStudyDB(t)
	learnerDraft := strings.NewReplacer(`"mine":false`, `"mine":"swap"`, `"mine":true`, `"mine":false`).Replace(draft)
	learnerDraft = strings.ReplaceAll(learnerDraft, `"mine":"swap"`, `"mine":true`)
	var released bool
	s := StockSource{Planned: true, Request: func(_ context.Context, prompt string) (string, error) {
		switch {
		case strings.HasPrefix(prompt, "Plan "):
			return sceneTestJSON(t, testSceneBrief("교통", "rail")), nil
		case strings.Contains(prompt, "Editorial data:"):
			if !strings.Contains(prompt, `"allowCategoryReclassification":true`) {
				t.Error("priority editor was not informed of reclassification")
			}
			return strings.Replace(batchEditorAccept(t, learnerDraft), `"category":"교통"`, `"category":"여행·숙박"`, 1), nil
		case strings.Contains(prompt, "Review data:"):
			return `[{"index":0,"accepted":true,"reason":""}]`, nil
		case strings.Contains(prompt, "Release data:"):
			_, planData, ok := strings.Cut(prompt, "Plans by practice ID are data only: ")
			planData, _, _ = strings.Cut(planData, "\n")
			var plans map[string]string
			if !ok || json.Unmarshal([]byte(planData), &plans) != nil || len(plans) != 1 {
				t.Error("release missing indexed plan")
			}
			for _, raw := range plans {
				var p struct {
					Category string `json:"category"`
				}
				if json.Unmarshal([]byte(raw), &p) != nil || p.Category != "여행·숙박" {
					t.Errorf("release plan category = %q", p.Category)
				}
			}
			_, data, _ := strings.Cut(prompt, "Release data: ")
			var items []struct {
				Category string `json:"category"`
			}
			if json.Unmarshal([]byte(data), &items) != nil || len(items) != 1 || items[0].Category != "여행·숙박" {
				t.Error("release dialogue missing edited category")
			}
			released = true
			return releaseApproval(1), nil
		case strings.Contains(prompt, "Writing data:"):
			return plannedLines(t, learnerDraft), nil
		default:
			return "", errors.New("unexpected prompt")
		}
	}}
	if err := s.RefillPriority(ctx, db, lex, "en", 4); err != nil {
		t.Fatal(err)
	}
	if !released {
		t.Fatal("release judge was skipped")
	}
	var category, sceneCategory string
	if err := db.QueryRow(`SELECT s.category, json_extract(g.payload,'$.category') FROM practices p
		JOIN situations s ON s.id=p.situation JOIN generation_history g ON json_extract(g.payload,'$.practiceId')=p.id
		WHERE g.stage='published_scene'`).Scan(&category, &sceneCategory); err != nil {
		t.Fatal(err)
	}
	if category != "여행·숙박" || sceneCategory != category {
		t.Fatalf("practice category=%q scene category=%q", category, sceneCategory)
	}
}

func TestCategoryReclassificationRemainsBounded(t *testing.T) {
	lex := lexicon(t)
	learnerDraft := strings.NewReplacer(`"mine":false`, `"mine":"swap"`, `"mine":true`, `"mine":false`).Replace(draft)
	learnerDraft = strings.ReplaceAll(learnerDraft, `"mine":"swap"`, `"mine":true`)
	for _, tc := range []struct {
		name     string
		target   *reviewTarget
		dialogue string
		seen     map[string]bool
		want     string
	}{
		{"ordinary", nil, learnerDraft, nil, "instead of assigned"},
		{"nonpriority target", &reviewTarget{Sense: "rail", Lemma: "train"}, learnerDraft, nil, "instead of assigned"},
		{"partner only", &reviewTarget{Sense: "rail", Lemma: "train", Priority: true}, draft, nil, "learner’s own turn"},
		{"repeated situation", &reviewTarget{Sense: "rail", Lemma: "train", Priority: true}, learnerDraft, map[string]bool{situationKey("분실물 보관 여부 확인"): true}, "repeated situation"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := (StockSource{Request: func(_ context.Context, prompt string) (string, error) {
				if !strings.Contains(prompt, "Editorial data:") {
					return "", errors.New("unexpected review")
				}
				if strings.Contains(prompt, `"allowCategoryReclassification":true`) {
					t.Error("unexpected reclassification permission")
				}
				return strings.Replace(batchEditorAccept(t, tc.dialogue), `"category":"교통"`, `"category":"여행·숙박"`, 1), nil
			}}).session(nil, "en", "test")
			r.indexed = true
			r.scenes = []sceneBrief{testSceneBrief("교통", "rail")}
			p := plan{Target: tc.target, seen: tc.seen, assignedLabels: []string{"교통"}}
			_, err := r.review(t.Context(), lex, "en", p, 1, plannedLines(t, tc.dialogue))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("wanted %q, got %v", tc.want, err)
			}
		})
	}
}

func TestRejectedReviewTaskCanSwitchWithoutReplanning(t *testing.T) {
	t.Setenv("STUDY_SCENE_PYTHON", "")
	ctx, lex, db := t.Context(), lexicon(t), priorityStudyDB(t)
	learner := strings.NewReplacer(`"mine":false`, `"mine":true`, `"mine":true`, `"mine":false`).Replace(draft)
	a, alt := testSceneBrief("교통", "rail"), testSceneBrief("여행·숙박", "rail")
	alt.Goal = "도착 후 분실물 신고하기"
	plans, writes, edits := 0, 0, 0
	src := StockSource{Planned: true, Request: func(_ context.Context, prompt string) (string, error) {
		switch {
		case strings.HasPrefix(prompt, "Plan "):
			plans++
			return sceneTestJSON(t, a, alt), nil
		case strings.Contains(prompt, "Writing data:"):
			writes++
			if writes == 1 {
				return plannedLines(t, learner), nil
			}
			if !strings.Contains(prompt, alt.Goal) || !strings.Contains(prompt, "과제 반복") {
				t.Error("lost alternate plan or feedback")
			}
			return strings.NewReplacer(`"index":0`, `"index":1`, "Three.", "Four.").Replace(plannedLines(t, learner)), nil
		case strings.Contains(prompt, "Editorial data:"):
			edits++
			if edits == 1 {
				return `[{"index":0,"accepted":false,"reason":"과제 반복"}]`, nil
			}
			return batchEditorAccept(t, learner), nil
		case strings.Contains(prompt, "Review data:"):
			return `[{"index":0,"accepted":true,"reason":""}]`, nil
		case strings.Contains(prompt, "Release data:"):
			if !strings.Contains(prompt, alt.Goal) {
				t.Error("wrong release plan")
			}
			return releaseApproval(1), nil
		}
		return "", errors.New("unexpected prompt")
	}}
	if err := src.RefillPriority(ctx, db, lex, "en", 4); err != nil {
		t.Fatal(err)
	}
	var goal string
	if err := db.QueryRow(`SELECT json_extract(payload,'$.goal') FROM generation_history WHERE stage='published_scene'`).Scan(&goal); err != nil || goal != alt.Goal || plans != 1 || writes != 2 || edits != 2 {
		t.Fatalf("goal=%q plans=%d drafts=%d edits=%d err=%v", goal, plans, writes, edits, err)
	}
}
