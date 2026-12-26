package generator

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func plannedLines(t *testing.T, raw string) string {
	t.Helper()
	var d struct {
		Lines json.RawMessage `json:"lines"`
	}
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatal(err)
	}
	return `[{"index":0,"lines":` + string(d.Lines) + `}]`
}

func TestBindingUsesSceneIndexInsteadOfCategoryOrPosition(t *testing.T) {
	a, b := testSceneBrief("교통", ""), testSceneBrief("일상", "")
	b.Goal = "비 오는 날의 계획 조정"
	scenes := []sceneBrief{a, b}
	items, err := bindDialogues(`[{"index":1,"lines":[{"text":"second"}]},{"index":0,"lines":[{"text":"first"}]}]`, "en", scenes)
	if err != nil || !strings.Contains(string(items[0]), "first") || !strings.Contains(string(items[1]), b.Goal) {
		t.Fatal(items, err)
	}
	for _, partial := range []string{
		`[{"index":0,"lines":[]},{"index":2,"lines":[]}]`,
		`[{"index":0,"lines":[]},{"lines":[]}]`,
		`[{"index":0,"lines":[]},{"index":1,"category":"교통","lines":[]}]`,
		`[{"index":0,"lines":[]},{"index":1,"lines":[]}]}`,
	} {
		got, err := bindDialogues(partial, "en", scenes)
		if err != nil || got[0] == nil || (strings.Contains(partial, `"index":1,"lines":[]`)) != (got[1] != nil) {
			t.Fatal(partial, got, err)
		}
	}
	for _, bad := range []string{
		`[{"index":0,"lines":[]},{"index":0,"lines":[]}]`,
		`[{"index":0,"index":1,"lines":[]},{"index":0,"lines":[]},{"index":1,"lines":[]}]`,
		`[{"index":0,"lines":[]}] trailing`,
		`[{"index":0,"lines":[]}] [{"index":1,"lines":[]}]`,
		`[{"index":0,"lines":[]},`,
	} {
		if _, err := bindDialogues(bad, "en", scenes); err == nil {
			t.Fatal(bad)
		}
	}
}
func TestWritingTaskCarriesOnlyTheSelectedEvidence(t *testing.T) {
	task := testSceneBrief("교통", "rail")
	p := plan{Curriculum: curriculum{Candidates: []curriculumSense{{Sense: "rail", Lemma: "train", Gloss: "railway cars", PartOfSpeech: "noun"}, {Sense: "teach", Lemma: "train", Gloss: "teach skills"}}}}
	prompt, err := p.writingPrompt("en", []sceneBrief{task}, nil)
	if err != nil || !strings.Contains(prompt, "railway cars") || !strings.Contains(prompt, "noun") || strings.Contains(prompt, "teach skills") {
		t.Fatal(prompt, err)
	}
	task.Sense = "missing"
	if _, err := p.writingPrompt("en", []sceneBrief{task}, nil); err == nil {
		t.Fatal("accepted unknown sense")
	}
}

func TestPlannedQuoteIsAnchoredToOneDictionaryEntry(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	raw := strings.Replace(draft, `"start":4,"end":9,"surface":"train"`, `"surface":"train!"`, 1)
	raw = strings.Replace(raw, "Our train!", "😀 Our train!", 1)
	raw = strings.Replace(raw, `"mine":false`, `"mine":false,"reading":"カナ"`, 1)
	p, err := parse(ctx, lex, strings.NewReader(raw), "en", plannedDialogue)
	if err != nil {
		t.Fatal(err)
	}
	u := p.Lines[0].Uses[0]
	if p.Lines[0].Reading != "" || u.Surface != "train" || u.Start != 7 || u.End != 12 || u.Sense != "rail" {
		t.Fatal(u)
	}
	if _, err := ParseDraft(ctx, lex, raw, "en"); err == nil {
		t.Fatal("legacy draft silently normalized")
	}
	for _, bad := range []string{
		strings.Replace(raw, "train!", "training!", 2),
		strings.Replace(raw, "train!", "next train!", 2),
		strings.Replace(raw, `"sense":"rail"`, `"sense":"tram"`, 1),
	} {
		if _, err := parse(ctx, lex, strings.NewReader(bad), "en", plannedDialogue); err == nil {
			t.Fatal(bad)
		}
	}
}
func TestExcerptLongestRegisteredInflection(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	for quote, want := range map[string]string{"trains outside": "trains", "train at platform": "train", "bad train": "", "train set for sale": "", "train set": "", "it": ""} {
		got, err := database.ExcerptForm(ctx, lex, "en", "rail", "train", quote)
		if err != nil || got != want {
			t.Fatal(quote, got, err)
		}
	}
}

func TestReplacementsRotateFailedTasksWithoutChangingPendingWork(t *testing.T) {
	var attempts rejectedTasks
	scenes := []sceneBrief{{Category: categories[0], Sense: "a", Goal: "친구에게 화분을 맡기기"}, {Category: categories[1], Sense: "b"}}
	attempts.remember(scenes, []wire.Practice{{ID: "changed", Category: categories[0]}}, map[string]sceneBrief{"changed": {Category: categories[1]}})
	p := plan{Interest: categories[0], Curriculum: curriculum{Candidates: []curriculumSense{{Sense: "a"}, {Sense: "b"}}}}
	attempts.adjust(&p)
	if p.labels(2)[0] != categories[1] || len(p.Curriculum.Candidates) != 1 || p.Curriculum.Candidates[0].Sense != "b" {
		t.Fatal(p)
	}
	for _, label := range p.labels(1) {
		if label == categories[0] {
			t.Fatal("singleton returned a previously failed category")
		}
	}
	renamed := testSceneBrief(categories[1], "")
	renamed.Goal = scenes[0].Goal
	if _, err := parseScenes(sceneTestJSON(t, renamed), p, 1); err == nil {
		t.Fatal("failed goal repeated under a different category")
	}
	staged := pendingGroup{Version: 2, Scenes: scenes}
	if staged.restore(p).labels(2)[0] != categories[0] {
		t.Fatal("lost staged category")
	}
	target := plan{Target: &reviewTarget{Sense: "a"}}
	attempts.adjust(&target)
	if target.attempted != nil || target.Target.Sense != "a" {
		t.Fatal(target)
	}
}

func TestMissingHistoricalSenseDoesNotDisableGeneration(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
	old, err := Parse(ctx, lex, strings.NewReader(draft), "")
	if err != nil {
		t.Fatal(err)
	}
	old.Lines[0].Uses[0].Sense = "retired-id"
	if err := database.Save(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	recordReview(t, db, old, 1)
	p, err := planForRefill(ctx, db, lex, "en", 100, nil)
	if err != nil || p.Target != nil {
		t.Fatal(p.Target, err)
	}
	if err := lex.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := planForRefill(ctx, db, lex, "en", 100, nil); err == nil {
		t.Fatal("database failures must not be mistaken for missing entries")
	}
}
