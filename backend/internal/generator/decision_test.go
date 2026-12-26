package generator

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestPlanChecksUseBeforeEliminatingAlternatives(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	p := plan{Target: &reviewTarget{Sense: "rail", Lemma: "train", Evidence: &curriculumSense{Sense: "rail", Lemma: "train"}, Previous: []string{"여행"}}}
	good := testSceneBrief("교통", "rail")
	bad := testSceneBrief("교통", "rail")
	bad.Decision.Response = "Which trainee?"
	for _, cases := range [][]sceneBrief{{bad, good}, {good, bad}, {good, good}} {
		got, err := p.feasibleOptions(ctx, lex, "en", sceneTestJSON(t, cases...), 1)
		if err != nil || len(got) != 1 || got[0].Decision.Response != good.Decision.Response {
			t.Fatal(got, err)
		}
	}
	other := testSceneBrief("교통", "rail")
	other.Decision.Condition = "역이 폐쇄될 예정"
	other.Decision.Response = "Can I get off the train here?"
	other.Decision.Outcome = "다른 역에서 내림"
	if got, err := p.feasibleOptions(ctx, lex, "en", sceneTestJSON(t, other, good), 1); err != nil || len(got) != 2 {
		t.Fatal(got, err)
	}
	var rejection *draftRejection
	if _, err := p.feasibleOptions(ctx, lex, "en", sceneTestJSON(t, bad), 1); !errors.As(err, &rejection) {
		t.Fatal(err)
	}
	if err := lex.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := p.feasibleOptions(ctx, lex, "en", sceneTestJSON(t, good), 1); !errors.Is(err, errLexicon) || errors.As(err, &rejection) {
		t.Fatal(err)
	}
}

func TestPlanningDistinguishesActualTaskAndHypothesis(t *testing.T) {
	a := testSceneBrief("교통", "")
	run := StockSource{}.session(nil, "en", "run")
	run.scenes = []sceneBrief{a}
	run.assigned["p"] = a
	items := []wire.Practice{{ID: "p", Category: a.Category, Title: "택배 찾기", Situation: "보관함의 비밀번호를 확인한다"}}
	writer, err := (plan{}).writingPrompt("en", []sceneBrief{a}, nil)
	if err != nil || strings.Contains(writer, a.Decision.Response) || strings.Contains(writer, a.Decision.IfChanged) || !strings.Contains(writer, a.Decision.Outcome) {
		t.Fatal(err, writer)
	}
	actual := run.releaseInstructions("judge", items, nil)
	if strings.Contains(actual, a.Decision.Response) || strings.Contains(actual, a.Decision.IfChanged) || strings.Contains(actual, a.Decision.Condition) || strings.Contains(actual, a.Decision.Outcome) || strings.Contains(actual, a.Goal) || !strings.Contains(actual, a.Function) {
		t.Fatal(actual)
	}
	stored := run.published(items)["p"]
	history := taskExamples([]string{stored}, 1)
	if len(history) != 1 || !strings.Contains(history[0], items[0].Situation) || strings.Contains(history[0], a.Decision.Outcome) || strings.Contains(history[0], a.Decision.IfChanged) {
		t.Fatal(history)
	}
	if goals := historyGoals([]string{stored}, nil); len(goals) != 1 || goals[0] != items[0].Situation {
		t.Fatal(goals)
	}
	if !strings.Contains(stored, a.Decision.IfChanged) {
		t.Fatal("lost original task")
	}
	for _, mutate := range []func(*sceneBrief){
		func(b *sceneBrief) { b.Decision = nil },
		func(b *sceneBrief) { b.Decision.Response = " " },
		func(b *sceneBrief) { b.Decision.IfChanged = b.Decision.Outcome },
	} {
		sc := testSceneBrief("교통", "")
		mutate(&sc)
		if _, err := parseScenes(sceneTestJSON(t, sc), plan{}, 1); err == nil {
			t.Fatal("accepted incomplete decision")
		}
	}
}

func TestDecisionSurfaceComesFromSpeech(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	for _, tc := range []struct{ lang, id, lemma, text, want string }{
		{"en", "rail", "train", "Which train?", "train"},
		{"en", "rail", "train", "Which train set?", ""},
		{"en", "rail", "train", "🚋 Two trains leave soon.", "trains"},
		{"en", "rail", "train", "A train or another train?", ""},
		{"ja", "ja:hurry", "急ぐ", "今は急いでください。", "急いで"},
		{"ja", "ja:arrive", "間に合う", "まだ間に合います。", "間に合います"},
		{"ja", "ja:arrive", "間に合う", "時間に合います。", ""},
	} {
		got, err := plannedSurface(ctx, lex, tc.lang, tc.text, curriculumSense{Sense: tc.id, Lemma: tc.lemma})
		if err != nil || got != tc.want {
			t.Errorf("%s: %q %v", tc.text, got, err)
		}
	}
}
func TestOptionalSuggestionCanYieldToNaturalSpeech(t *testing.T) {
	a := testSceneBrief("교통", "rail")
	a.Decision.Response = "Can we walk?"
	p := plan{Curriculum: curriculum{Candidates: []curriculumSense{{Sense: "rail", Lemma: "train"}}}}
	got, err := p.feasibleOptions(t.Context(), lexicon(t), "en", sceneTestJSON(t, a), 1)
	if err != nil || len(got) != 1 || got[0].Sense != "" || got[0].Decision.Surface != "" {
		t.Fatal(got, err)
	}
}
func TestPlanningWithInstalledDictionary(t *testing.T) {
	path := os.Getenv("STUDY_LOOKUP_DB")
	if path == "" {
		t.Skip("requires installed lexicon")
	}
	ctx := t.Context()
	lex, err := database.OpenLexicon(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer lex.Close()
	for _, tc := range []struct{ lang, lemma, text, want string }{
		{"en", "get it", "I get it now.", "get it"},
		{"ja", "折る", "ここで折っておくね。", "折って"},
		{"ja", "折る", "このチラシをじゃばらに折って、うちわ代わりにしよう。", "折って"},
	} {
		var id string
		if err := lex.QueryRowContext(ctx, "SELECT id FROM senses WHERE lang=? AND lemma=? ORDER BY id LIMIT 1", tc.lang, tc.lemma).Scan(&id); err != nil {
			t.Fatal(err)
		}
		got, err := plannedSurface(ctx, lex, tc.lang, tc.text, curriculumSense{Sense: id, Lemma: tc.lemma})
		if err != nil || got != tc.want {
			t.Errorf("%s: %q %v", tc.text, got, err)
		}
	}
}

func TestPrivateWorkingDescriptionIsNotPublishedMetadata(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	raw := strings.Replace(draft, "기차를 기다리며", "Waiting for the train", 1)
	if _, err := parse(ctx, lex, strings.NewReader(raw), "en", legacyDraft); err == nil {
		t.Fatal("accepted untranslated public metadata")
	}
	p, err := parse(ctx, lex, strings.NewReader(raw), "en", plannedDialogue)
	if err != nil {
		t.Fatal(err)
	}
	valid := batchEditorAccept(t, draft)
	var reports []map[string]any
	if err := json.Unmarshal([]byte(valid), &reports); err != nil {
		t.Fatal(err)
	}
	reports[0]["situation"] = "Waiting for the train"
	bad, err := json.Marshal(reports)
	if err != nil {
		t.Fatal(err)
	}
	if _, reasons, err := ApplyEditorial(string(bad), []wire.Practice{p}); err != nil || len(reasons) != 1 || reasons[0] == "" {
		t.Fatal("accepted non-Korean editorial description")
	}
}

func TestPlannedSenseMustBeSpokenByLearner(t *testing.T) {
	scene := testSceneBrief("교통", "rail")
	p := wire.Practice{ID: "id", Lines: []wire.Line{
		{Mine: false, Uses: []wire.Usage{{Sense: "rail"}}},
		{Mine: true, Uses: []wire.Usage{{Sense: "tram"}}},
	}}
	r := StockSource{}.session(nil, "en", "test")
	r.indexed = true
	r.scenes = []sceneBrief{scene}
	if err := r.checkBrief(0, p); err == nil {
		t.Fatal("only partner uses the assigned sense")
	}
	p.Lines[1].Uses[0].Sense = "rail"
	if err := r.checkBrief(0, p); err != nil {
		t.Fatal(err)
	}
	p.Lines[1].Uses = nil
	r.scenes[0].Sense = ""
	if err := r.checkBrief(0, p); err != nil {
		t.Fatal("unassigned listening opportunity rejected", err)
	}
}

func TestLastOpenSlotChoosesOneFeasibleTask(t *testing.T) {
	a, b := testSceneBrief("교통", ""), testSceneBrief("일상", "")
	b.Goal = "친구와 집안일 분담하기"
	p := plan{}
	ctx, lex := t.Context(), lexicon(t)
	opts, err := p.feasibleOptions(ctx, lex, "en", sceneTestJSON(t, a, b), 1)
	if err != nil || len(opts) != 2 {
		t.Fatal(opts, err)
	}
	prompt, err := p.writeSlots("en", opts, nil, 1)
	if err != nil || !strings.Contains(prompt, "ONE remaining slot") {
		t.Fatal(err, prompt)
	}
	_, chosen, err := selectDialogue(`[{"index":1,"lines":[]}]`, opts)
	if err != nil || chosen != 1 {
		t.Fatal(chosen, err)
	}
	a.Decision = nil
	opts, err = p.feasibleOptions(ctx, lex, "en", sceneTestJSON(t, a, b), 1)
	if err != nil || len(opts) != 1 || opts[0].Goal != b.Goal {
		t.Fatal(opts, err)
	}
	if got, err := p.feasibleOptions(ctx, lex, "en", sceneTestJSON(t, a, b), 2); err != nil || len(got) != 1 || got[0].Goal != b.Goal {
		t.Fatal("invalid task discarded a usable sibling", got, err)
	}
}

func TestSameGoalDoesNotAliasSpare(t *testing.T) {
	a, b := testSceneBrief("교통", "rail"), testSceneBrief("교통", "rail")
	b.Decision.Condition = "기차가 이미 떠남"
	g := pendingGroup{Scenes: []sceneBrief{a, b}}
	if _, err := g.selectOption(`[{"index":1,"lines":[]}]`); err != nil || g.Scenes[0].Decision != b.Decision || g.Alternative.Decision != a.Decision {
		t.Fatal(g, err)
	}
}

func TestWriterSeesVerifiedFormWithoutThePlannersAnswer(t *testing.T) {
	sc := testSceneBrief("교통", "rail")
	sc.Decision.Response = "We can catch the train."
	sc.Decision.Surface = "train"
	d := sc.assignment().Decision
	if d.Surface != "train" || d.Response != "" || d.IfChanged != "" {
		t.Fatal(d)
	}
	sc.Sense = ""
	if sc.assignment().Decision.Surface != "" {
		t.Fatal("retired assignment left a stale form")
	}
}
