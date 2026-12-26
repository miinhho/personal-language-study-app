package generator

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestLocalizationUsesExistingRewriteAndAllJudges(t *testing.T) {
	t.Setenv("STUDY_SCENE_PYTHON", "")
	foreign := strings.NewReplacer("오늘 안에 낼 수 있을 것 같아요?", "今天可以提交吗？", "まにあいます。", "間に合います。", "제시간에 맞추다", "").Replace(newJapanese)
	for _, tc := range []struct {
		name, input string
		localized   bool
	}{
		{"display fields only", foreign, true},
		{"wrong dictionary identity", strings.Replace(foreign, "ja:arrive", "rail", 1), false},
		{"wrong source language", strings.Replace(foreign, "何時ごろですか？", "What time?", 1), false},
		{"wrong range", strings.Replace(foreign, `"end":6`, `"end":5`, 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, lex := t.Context(), lexicon(t)
			db := studyDB(t, filepath.Join(t.TempDir(), "stock.db"))
			var requests, writes, translations atomic.Int32
			source := StockSource{Planned: true, Request: func(ctx context.Context, prompt string) (string, error) {
				requests.Add(1)
				switch {
				case strings.HasPrefix(prompt, "Plan "):
					return sceneTestJSON(t, testSceneBrief("업무", "")), nil
				case strings.Contains(prompt, "Writing data:"):
					if writes.Add(1) == 1 {
						return plannedLines(t, tc.input), nil
					}
					return plannedLines(t, newJapanese), nil
				case strings.Contains(prompt, "Localization data:"):
					translations.Add(1)
					if strings.Contains(prompt, "今天") || !strings.Contains(prompt, "今日中に出せそうですか？") {
						return "", errors.New("wrong translation context")
					}
					return `[{"index":2,"value":"제시간에 맞추다"},{"index":0,"value":"오늘 안에 낼 수 있을 것 같아요?"},{"index":1,"value":"まにあいます。"}]`, nil
				case strings.Contains(prompt, "Editorial data:"):
					return batchEditorAccept(t, newJapanese), nil
				case strings.Contains(prompt, "Review data:"):
					return `[{"index":0,"accepted":true,"reason":"","contrast":"두 대화에서 화자와 시점이 일치한다."}]`, nil
				case strings.Contains(prompt, "Release data:"):
					return releaseApproval(1), nil
				}
				return "", errors.New("unexpected request")
			}}
			if err := source.Refill(ctx, db, lex, "ja", 1, 1); err != nil {
				t.Fatal(err)
			}
			if requests.Load() != 6 || writes.Load()+translations.Load() != 2 || (translations.Load() == 1) != tc.localized {
				t.Fatal(requests.Load(), writes.Load(), translations.Load())
			}
			var raw string
			if err := db.QueryRow("SELECT payload FROM outbox").Scan(&raw); err != nil {
				t.Fatal(err)
			}
			var p wire.Practice
			if err := json.Unmarshal([]byte(raw), &p); err != nil {
				t.Fatal(err)
			}
			if p.Lines[1].Text != "間に合います。" || p.Lines[1].Reading != "まにあいます。" || p.Lines[0].Translation != "오늘 안에 낼 수 있을 것 같아요?" || p.Lines[1].Uses[0].Meaning != "제시간에 맞추다" {
				t.Fatal(raw)
			}
		})
	}
}

func TestLocalizationRejectsInvalidEditsAndStaleTarget(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	var item struct {
		Lines jsontext.Value `json:"lines"`
	}
	if err := json.Unmarshal([]byte(strings.Replace(newJapanese, "세 시예요.", "三点。", 1)), &item); err != nil {
		t.Fatal(err)
	}
	g := pendingGroup{Count: 1, Scenes: []sceneBrief{testSceneBrief("업무", "")}, Revisions: map[string]*draftRevision{"업무": {InvalidDraft: true, PreviousLines: item.Lines}}}
	if batch, err := g.localization(ctx, lex, "ja", plan{Target: &reviewTarget{Sense: "ja:hurry", Lemma: "急ぐ"}}); err != nil || batch != nil {
		t.Fatal(batch, err)
	}
	for _, reply := range []string{
		`[{"index":0,"value":"세 시예요.","text":"변조"}]`,
		`[{"index":0,"value":"세 시예요."},{"index":0,"value":"네 시예요."}]`,
		`[{"index":1,"value":"세 시예요."}]`,
		`[{"index":0,"value":"三点。"}]`,
		plannedLines(t, newJapanese),
	} {
		batch, err := g.localization(ctx, lex, "ja", plan{})
		if err != nil || batch == nil {
			t.Fatal(batch, err)
		}
		raw, err := batch.apply(reply)
		if err != nil {
			t.Fatal(err)
		}
		r := StockSource{Planned: true}.session(nil, "ja", "test")
		r.scenes = g.Scenes
		r.indexed = true
		ps, rejected, err := r.validateDrafts(ctx, lex, "ja", plan{}, 1, raw)
		if err != nil || rejected == nil || len(ps) > 0 {
			t.Fatal(ps, rejected, err)
		}
	}
}
