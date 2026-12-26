package generator

import (
	"context"
	"encoding/json/v2"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

func TestRevisionPublishesSiblingAndSurvivesBudgetStop(t *testing.T) {
	t.Setenv("STUDY_SCENE_PYTHON", "")
	ctx, lex := t.Context(), lexicon(t)
	db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
	a, b := testSceneBrief("교통", ""), testSceneBrief("일상", "")
	b.Goal = "집 앞 소음 확인"
	plans := sceneTestJSON(t, a, b)
	first := strings.TrimSuffix(plannedLines(t, draft), "]") + "," + strings.Replace(strings.TrimPrefix(plannedLines(t, tramDialogue), "["), `"index":0`, `"index":1`, 1)
	changed := strings.Replace(tramDialogue, "Is it noisy here?", "Is it loud here?", 1)
	stop := errors.New("no daily calls left")
	var writes, editors, checks, releases, planned atomic.Int32
	var preflight []int
	src := StockSource{Planned: true, BeforeGroup: func(n int) error {
		preflight = append(preflight, n)
		if len(preflight) == 2 {
			return stop
		}
		return nil
	}, Request: func(_ context.Context, prompt string) (string, error) {
		switch {
		case strings.HasPrefix(prompt, "Plan "):
			if planned.Add(1) > 1 {
				return "", errors.New("replanned failed sibling")
			}
			return plans, nil
		case strings.Contains(prompt, "Writing data: "):
			if writes.Add(1) == 1 {
				return first, nil
			}
			if !strings.Contains(prompt, "Is it noisy here?") || !strings.Contains(prompt, "질문이 어색합니다") || strings.Contains(prompt, "Our train!") || !strings.Contains(prompt, `"index":0`) || strings.Contains(prompt, `"index":1`) {
				return "", errors.New("wrong rewrite context")
			}
			return plannedLines(t, changed), nil
		case strings.Contains(prompt, "Editorial data: "):
			if editors.Add(1) == 1 {
				return batchEditorAccept(t, draft, tramDialogue), nil
			}
			if !strings.Contains(prompt, "Is it loud here?") || strings.Contains(prompt, "Our train!") {
				return "", errors.New("edited a published sibling or old draft")
			}
			return batchEditorAccept(t, changed), nil
		case strings.Contains(prompt, "Review data: "):
			if checks.Add(1) == 1 {
				return `[{"index":0,"accepted":true,"reason":"","contrast":"두 대화에서 화자와 시점이 일치한다."},{"index":1,"accepted":false,"reason":"질문이 어색합니다"}]`, nil
			}
			return `[{"index":0,"accepted":true,"reason":"","contrast":"두 대화에서 화자와 시점이 일치한다."}]`, nil
		case strings.Contains(prompt, "Release data: "):
			if releases.Add(1) == 2 && (!strings.Contains(prompt, "Is it loud here?") || strings.Contains(prompt, "Our train!")) {
				return "", errors.New("wrong release candidates")
			}
			return releaseApproval(1), nil
		}
		return "", errors.New("unexpected call")
	}}
	if err := src.Refill(ctx, db, lex, "en", 2, 2); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	if n, err := database.Unread(ctx, db, "en"); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if p, err := database.PendingReview(ctx, db, "en"); err != nil || !strings.Contains(p, "Is it noisy here?") || strings.Contains(p, "Our train!") {
		t.Fatal(p, err)
	}
	for _, invalid := range []StockSource{{Planned: true}, {Request: src.Request}} {
		if err := invalid.Refill(ctx, db, lex, "en", 2, 2); err == nil {
			t.Fatal("resumed with invalid source")
		}
		var leases int
		if err := db.QueryRow("select count(*) from refill_leases").Scan(&leases); err != nil || leases != 0 {
			t.Fatal(leases, err)
		}
	}
	if err := src.Refill(ctx, db, lex, "en", 2, 2); err != nil {
		t.Fatal(err)
	}
	if n, err := database.Unread(ctx, db, "en"); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if len(preflight) != 3 || preflight[0] != 5 || preflight[1] != 4 || preflight[2] != 4 || writes.Load() != 2 || editors.Load() != 2 || checks.Load() != 2 || releases.Load() != 2 {
		t.Fatal(preflight, writes.Load(), editors.Load(), checks.Load(), releases.Load())
	}
	if p, err := database.PendingReview(ctx, db, "en"); err != nil || p != "" {
		t.Fatal(p, err)
	}
	var groups int
	if err := db.QueryRow("SELECT count(DISTINCT run_id) FROM generation_history WHERE stage='published_scene'").Scan(&groups); err != nil || groups != 2 {
		t.Fatal(groups, err)
	}
	var linked int
	if err := db.QueryRow(`SELECT count(*) FROM generation_history child
 JOIN generation_history parent ON parent.run_id=json_extract(child.payload,'$.rewriteOf')
 WHERE child.stage='selection' AND parent.stage='selection' AND child.run_id<>parent.run_id`).Scan(&linked); err != nil || linked != 1 {
		t.Fatal("missing link from rewritten draft to first review", linked, err)
	}
}

func TestRewriteRefreshesExactDictionaryEvidenceAndSkipsUnavailableSenses(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	p := plan{stockSenses: map[string]bool{"tram": true}}
	g := pendingGroup{Count: 3, Scenes: []sceneBrief{testSceneBrief("일상", "tram"), testSceneBrief("업무", "obsolete"), testSceneBrief("교통", "rail")}, Revisions: map[string]*draftRevision{"일상": {}, "교통": {}, "업무": {}}}
	if err := g.refreshRevisions(ctx, lex, "en", &p, 3); err != nil {
		t.Fatal(err)
	}
	if g.Count != 1 || g.Scenes[0].Sense != "" || g.Revisions["교통"].Suggested == nil || g.Revisions["교통"].Suggested.Gloss != "railway cars" {
		t.Fatal(g, p)
	}
}

func TestUnchangedRewriteSkipsJudgesAndDoesNotRejectTranslationFix(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	p, err := ParseDraft(ctx, lex, draft, "en")
	if err != nil {
		t.Fatal(err)
	}
	p.Lines[0].Uses[0].Start = 0
	lines, err := json.Marshal(p.Lines)
	if err != nil {
		t.Fatal(err)
	}
	scene := testSceneBrief("교통", "")
	source := StockSource{Planned: true, Request: func(context.Context, string) (string, error) {
		t.Error("called a reviewer for unchanged content")
		return "", errors.New("unexpected call")
	}}
	r := source.session(nil, "en", "new-run")
	r.indexed = true
	r.scenes = []sceneBrief{scene}
	r.previous = map[string]*draftRevision{"교통": {PreviousLines: lines, Reason: "번역 오류"}}
	accepted, err := r.review(ctx, lex, "en", plan{}, 1, plannedLines(t, draft))
	if len(accepted) != 0 || err == nil || !strings.Contains(err.Error(), "repeated rejected dialogue") {
		t.Fatal(accepted, err)
	}
	fixed := strings.Replace(draft, "우리 기차야!", "우리 기차다!", 1)
	ok, rejection, err := r.validateDrafts(ctx, lex, "en", plan{}, 1, plannedLines(t, fixed))
	if err != nil || rejection != nil || len(ok) != 1 {
		t.Fatal(ok, rejection, err)
	}
	r.previous["교통"].InvalidDraft = true
	if r.previous["교통"].unchanged(p.Lines) {
		t.Fatal("parse error cannot veto a correction of offsets")
	}
}

func TestRewriteNeverRelaxesReviewSense(t *testing.T) {
	p := plan{Target: &reviewTarget{Sense: "rail"}}
	g := pendingGroup{Count: 1, Scenes: []sceneBrief{testSceneBrief("교통", "rail")}, Revisions: map[string]*draftRevision{"교통": {}}}
	if err := g.refreshRevisions(t.Context(), nil, "en", &p, 1); err != nil || g.Scenes[0].Sense != "rail" || g.Revisions["교통"].Suggested != nil {
		t.Fatal(g, err)
	}
}

func TestUnreadableGroupPreservesPlanAcrossRestart(t *testing.T) {
	t.Setenv("STUDY_SCENE_PYTHON", "")
	for _, broken := range []string{`[{"index":0,"lines":[]}]}`, `[{"index":0,"lines":[]},{"index":0,"lines":[]}]`} {
		ctx, lex := t.Context(), lexicon(t)
		path := filepath.Join(t.TempDir(), "study.db")
		db := studyDB(t, path)
		a, b := testSceneBrief("교통", ""), testSceneBrief("일상", "")
		b.Goal = "집 앞 소음 확인"
		stop := errors.New("interrupted before rewrite")
		plans, writes := 0, 0
		source := StockSource{Planned: true, Request: func(_ context.Context, prompt string) (string, error) {
			switch {
			case strings.HasPrefix(prompt, "Plan "):
				plans++
				return sceneTestJSON(t, a, b), nil
			case strings.Contains(prompt, "Writing data:"):
				writes++
				if writes == 1 {
					return broken, nil
				}
				if !strings.Contains(prompt, a.Goal) || !strings.Contains(prompt, b.Goal) || strings.Contains(prompt, `"previousLines"`) {
					return "", errors.New("lost task or leaked ambiguous draft")
				}
				if writes == 2 {
					return "", stop
				}
				return strings.TrimSuffix(plannedLines(t, draft), "]") + "," + strings.Replace(strings.TrimPrefix(plannedLines(t, tramDialogue), "["), `"index":0`, `"index":1`, 1), nil
			case strings.Contains(prompt, "Editorial data:"):
				return batchEditorAccept(t, draft, tramDialogue), nil
			case strings.Contains(prompt, "Review data:"):
				return `[{"index":0,"decision":"ok","contrast":"화자와 시점이 일치한다."},{"index":1,"decision":"ok","contrast":"화자와 시점이 일치한다."}]`, nil
			case strings.Contains(prompt, "Release data:"):
				return releaseApproval(2), nil
			}
			return "", errors.New("unexpected call")
		}}
		if err := source.Refill(ctx, db, lex, "en", 2, 2); !errors.Is(err, stop) {
			t.Fatal(err)
		}
		if count, err := database.Unread(ctx, db, "en"); err != nil || count != 0 {
			t.Fatal(count, err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		db = studyDB(t, path)
		if err := source.Refill(ctx, db, lex, "en", 2, 2); err != nil {
			t.Fatal(err)
		}
		if count, err := database.Unread(ctx, db, "en"); err != nil || count != 2 || plans != 1 || writes != 3 {
			t.Fatal(count, err, plans, writes)
		}
	}
}

func TestBadOptionRetriesWritingOnly(t *testing.T) {
	t.Setenv("STUDY_SCENE_PYTHON", "")
	ctx, lex := t.Context(), lexicon(t)
	path := filepath.Join(t.TempDir(), "study.db")
	db := studyDB(t, path)
	a, b := testSceneBrief("교통", ""), testSceneBrief("일상", "")
	b.Goal = "집 앞 소음 확인"
	plans, writes := 0, 0
	stop := errors.New("interrupt writer")
	source := StockSource{Planned: true, Request: func(_ context.Context, prompt string) (string, error) {
		switch {
		case strings.HasPrefix(prompt, "Plan "):
			plans++
			return sceneTestJSON(t, a, b), nil
		case strings.Contains(prompt, "Writing data:"):
			writes++
			if writes == 1 {
				return `[{"index":7,"lines":[]}]`, nil
			}
			if !strings.Contains(prompt, a.Goal) || strings.Contains(prompt, b.Goal) {
				return "", errors.New("missing assignment")
			}
			if writes == 2 {
				return "", stop
			}
			return plannedLines(t, draft), nil
		case strings.Contains(prompt, "Editorial data:"):
			return batchEditorAccept(t, draft), nil
		case strings.Contains(prompt, "Review data:"):
			return `[{"index":0,"decision":"ok","contrast":"화자와 시점이 일치한다."}]`, nil
		case strings.Contains(prompt, "Release data:"):
			return releaseApproval(1), nil
		}
		return "", errors.New("unexpected request")
	}}
	if err := source.Refill(ctx, db, lex, "en", 1, 1); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = studyDB(t, path)
	if err := source.Refill(ctx, db, lex, "en", 1, 1); err != nil {
		t.Fatal(err)
	}
	if n, err := database.Unread(ctx, db, "en"); err != nil || n != 1 || plans != 1 || writes != 3 {
		t.Fatal(n, err, plans, writes)
	}
}

func TestRevisionPrefersLocalDefectsAndKeepsOneReserve(t *testing.T) {
	a, b, c := categories[0], categories[1], categories[2]
	g := pendingGroup{RunID: "partial", Scenes: []sceneBrief{testSceneBrief(a, ""), testSceneBrief(b, ""), testSceneBrief(c, "")}}
	raw, err := g.queueRevisions(map[string]*draftRevision{
		a: {ReconsiderTask: true, Reason: "conflicting goals"},
		b: {InvalidDraft: true, Reason: "invalid range"},
		c: {Reason: "inaccurate translation"},
	}, 2)
	if err != nil {
		t.Fatal(err)
	}
	var next pendingGroup
	if err := json.Unmarshal([]byte(raw), &next); err != nil {
		t.Fatal(err)
	}
	if next.Count != 2 || next.Scenes[0].Category != b || next.Scenes[1].Category != c || next.Revisions[a] != nil || g.Scenes[0].Category != a {
		t.Fatal("repair lost priority, reserve or original order", next)
	}
}
