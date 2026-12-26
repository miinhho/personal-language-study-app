package generator

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestSourceOnlyDraftCannotPublishWithoutValidCorrection(t *testing.T) {
	t.Setenv("STUDY_SCENE_PYTHON", "")
	ctx, lex := t.Context(), lexicon(t)
	foreign := strings.NewReplacer("오늘 안에 낼 수 있을 것 같아요?", "今天可以提交吗？", "제시간에 맞추다", "間に合う").Replace(newJapanese)
	corrections, releases := 0, 0
	source := StockSource{Planned: true, Request: func(_ context.Context, prompt string) (string, error) {
		switch {
		case strings.Contains(prompt, "Editorial data:"):
			return batchEditorAccept(t, newJapanese), nil
		case strings.Contains(prompt, "Review data:"):
			return approvalForPrompt(t, prompt, ""), nil
		case strings.Contains(prompt, "Correction data:"):
			corrections++
			return `{"edits":[{"line":1,"field":"meaning","use":0,"value":"間に合う"}]}`, nil
		case strings.Contains(prompt, "Release data:"):
			releases++
			return releaseApproval(1), nil
		}
		return "", errors.New("unexpected request")
	}}
	db := studyDB(t, filepath.Join(t.TempDir(), "stock.db"))
	run := source.session(db, "ja", "test")
	run.indexed = true
	run.scenes = []sceneBrief{testSceneBrief("업무", "")}
	run.revisions = make(map[string]*draftRevision)
	ready, err := run.review(ctx, lex, "ja", plan{}, 1, plannedLines(t, foreign))
	var rejected *draftRejection
	if !errors.As(err, &rejected) || len(ready) != 0 || corrections != 1 || releases != 0 {
		t.Fatalf("ready=%v err=%v corrections=%d releases=%d", ready, err, corrections, releases)
	}
}

func TestIndexedSiblingSurvivesInvalidBinding(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	run := (StockSource{Planned: true}).session(nil, "en", "test")
	run.indexed = true
	run.scenes = []sceneBrief{testSceneBrief("교통", ""), testSceneBrief("일상", "")}
	run.revisions = make(map[string]*draftRevision)
	raw := strings.TrimSuffix(plannedLines(t, draft), "]") + `,{"index":1,"lines":[],"unexpected":true}]}`
	ready, rejected, err := run.validateDrafts(ctx, lex, "en", plan{}, 2, raw)
	if err != nil || rejected == nil || len(ready) != 1 || run.revisions["일상"] == nil || !run.revisions["일상"].InvalidDraft {
		t.Fatalf("ready=%v rejected=%v err=%v revisions=%v", ready, rejected, err, run.revisions)
	}
}
