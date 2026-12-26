package generator

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

func testSceneBrief(category, sense string) sceneBrief {
	return sceneBrief{
		Decision: &speakingDecision{Condition: "직원이 막차를 안내함", Response: "Which train should I take?", Surface: "train", Outcome: "탑승할 열차 결정", IfChanged: "운행이 끝나면 다른 노선을 묻는다"},
		Category: category, Goal: "분실물 보관 여부 확인", Setting: "역 분실물 센터",
		Function: "정보 확인하기", GrammarFocus: "Could you check ...?",
		LearnerRole: "지갑을 잃어버린 승객", PartnerRole: "분실물 담당 직원",
		Stage: "열차에서 내린 직후", Register: "정중한 존댓말", Difficulty: "초급",
		Sense: sense,
	}
}

func sceneTestJSON(t *testing.T, briefs ...sceneBrief) string {
	t.Helper()
	b, err := json.Marshal(briefs)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSceneBriefValidation(t *testing.T) {
	p := plan{}
	p.Curriculum.Candidates = []curriculumSense{{Sense: "rail"}}
	p.Curriculum.Contrasts = []curriculumSense{{Sense: "teach"}}
	valid := testSceneBrief(categories[0], "rail")
	raw := sceneTestJSON(t, valid)
	got, err := parseScenes(raw, p, 1)
	if err != nil || len(got) != 1 || got[0].Sense != "rail" {
		t.Fatalf("valid brief: %v %v", got, err)
	}
	contrast := valid
	contrast.Sense = "teach"
	if _, err := parseScenes(sceneTestJSON(t, contrast), p, 1); err != nil {
		t.Fatalf("grounded contrast rejected: %v", err)
	}
	for name, mutate := range map[string]func(*sceneBrief){
		"unknown category":  func(b *sceneBrief) { b.Category = "unknown" },
		"ungrounded sense":  func(b *sceneBrief) { b.Sense = "invented" },
		"empty goal":        func(b *sceneBrief) { b.Goal = " " },
		"empty function":    func(b *sceneBrief) { b.Function = "" },
		"empty grammar":     func(b *sceneBrief) { b.GrammarFocus = " " },
		"long function":     func(b *sceneBrief) { b.Function = strings.Repeat("가", 121) },
		"long grammar":      func(b *sceneBrief) { b.GrammarFocus = strings.Repeat("가", 161) },
		"empty stage":       func(b *sceneBrief) { b.Stage = "" },
		"same roles":        func(b *sceneBrief) { b.PartnerRole = b.LearnerRole },
		"short progression": func(b *sceneBrief) { b.Progression = []string{"질문", "답변"} },
		"repeated action":   func(b *sceneBrief) { b.Progression = []string{"질문", "질문!", "답변"} },
	} {
		t.Run(name, func(t *testing.T) {
			b := valid
			mutate(&b)
			if _, err := parseScenes(sceneTestJSON(t, b), p, 1); err == nil {
				t.Fatal("accepted invalid brief")
			}
		})
	}
	for name, input := range map[string]string{
		"unknown field":   strings.Replace(raw, `"goal":`, `"extra":true,"goal":`, 1),
		"duplicate field": strings.Replace(raw, `"goal":`, `"goal":"other","goal":`, 1),
		"trailing data":   raw + "{}",
		"wrong count":     "[]",
		"object":          strings.TrimSuffix(strings.TrimPrefix(raw, "["), "]"),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := parseScenes(input, p, 1); err == nil {
				t.Fatal("accepted invalid JSON")
			}
		})
	}
}

func TestSceneBriefHistoryAndTargets(t *testing.T) {
	p := plan{Target: &reviewTarget{Sense: "rail", Previous: []string{"이전 목표"}}, PriorScenes: []string{"앞선 목표"}}
	b := testSceneBrief(categories[0], "rail")
	for _, goal := range []string{"이전 목표!", "앞선 목표"} {
		b.Goal = goal
		if _, err := parseScenes(sceneTestJSON(t, b), p, 1); err == nil {
			t.Fatalf("accepted previous goal %q", goal)
		}
	}
	b.Goal, b.Sense = "새로운 목표", ""
	if _, err := parseScenes(sceneTestJSON(t, b), p, 1); err == nil {
		t.Fatal("accepted missing target")
	}
	b.Sense = "rail"
	second := b
	second.Category = categories[1]
	if _, err := parseScenes(sceneTestJSON(t, b, second), p, 2); err == nil {
		t.Fatal("accepted duplicate goals")
	}
	second.Goal = "다른 목표"
	second.Category = b.Category
	if _, err := parseScenes(sceneTestJSON(t, b, second), p, 2); err == nil {
		t.Fatal("accepted duplicate categories")
	}
}

func TestSceneBriefBatchRequiresDistinctSelectedSenses(t *testing.T) {
	p := plan{}
	p.Curriculum.Candidates = []curriculumSense{{Sense: "rail"}}
	labels := p.labels(2)
	first := testSceneBrief(labels[0], "rail")
	second := testSceneBrief(labels[1], "rail")
	second.Goal = "매표소 운영 시간 확인"
	if _, err := parseScenes(sceneTestJSON(t, first, second), p, 2); err == nil {
		t.Fatal("accepted duplicate selected sense")
	}
	second.Sense = ""
	if _, err := parseScenes(sceneTestJSON(t, first, second), p, 2); err != nil {
		t.Fatalf("optional sense rejected: %v", err)
	}
}

func TestScenePromptAndDraftData(t *testing.T) {
	p := plan{RecentByCategory: map[string][]string{categories[0]: {"최근 상황"}}, PriorScenes: []string{"이전 상황"},
		FunctionPractice: []database.FunctionPractice{{Function: "정보 확인하기", GrammarFocus: "Could you check ...?", Practices: 2}}}
	prompt, err := scenePrompt(p, "ja", 1)
	if err != nil || !strings.Contains(prompt, "Japanese") || !strings.Contains(prompt, "최근 상황") || !strings.Contains(prompt, "이전 상황") || !strings.Contains(prompt, `"functionPractice"`) || !strings.Contains(prompt, "정보 확인하기") {
		t.Fatalf("prompt: %s %v", prompt, err)
	}
	if _, err := scenePrompt(p, "xx", 1); err == nil {
		t.Fatal("accepted unsupported language")
	}
	if _, err := scenePrompt(p, "en", 0); err == nil {
		t.Fatal("accepted empty batch")
	}
	brief := testSceneBrief(categories[0], "")
	if data, err := p.writingPrompt("ja", []sceneBrief{brief}, nil); err != nil || !strings.Contains(data, brief.Goal) || !strings.Contains(data, "grammarFocus") || !strings.Contains(data, brief.Function) {
		t.Fatal("draft prompt missing brief")
	}
}

func TestOlderUnplannedScenesReachReleaseJudge(t *testing.T) {
	prior := []string{"최근 목표", "두 번째", "세 번째", "네 번째", "공항철도에서 환승할 역과 승강장 묻기"}
	history := historyGoals([]string{`{"goal":"최근 목표"}`}, prior)
	if len(history) != 5 {
		t.Fatal(history)
	}
	neighbors, err := nearestGoals(history, 1, [][]float64{{0.01, 0.02, 0.03, 0.04, 0.98, 1}})
	if err != nil {
		t.Fatal(err)
	}
	r := reviewSession{scenes: []sceneBrief{testSceneBrief("교통", "")}}
	prompt := r.releaseInstructions("judge", nil, neighbors)
	if !strings.Contains(prompt, prior[4]) || strings.Contains(prompt, prior[1]) {
		t.Fatal(prompt)
	}
}

func TestPlanningDoesNotInferCategoriesFromArrayPosition(t *testing.T) {
	p := plan{}
	labels := p.labels(2)
	a, c := testSceneBrief(labels[0], ""), testSceneBrief(labels[1], "")
	c.Goal = "환승 방법 문의"
	got, err := parseScenes(sceneTestJSON(t, c, a), p, 2)
	if err != nil || got[0].Category != labels[1] || got[1].Category != labels[0] {
		t.Fatal(got, err)
	}
	a.Category = ""
	if _, err := parseScenes(sceneTestJSON(t, a, c), p, 2); err == nil {
		t.Fatal("missing category displaced another assignment")
	}
}

func TestTargetHistoryPreservesDecisionsAcrossCategories(t *testing.T) {
	p := plan{Target: &reviewTarget{Sense: "rail"}}
	p.includeTargetTasks([]string{

		`{"sense":"different-planned-sense","goal":"탑승","grammarFocus":"which","progression":["노선 선택","환승 결정"],"practiceId":"private-practice-identifier"}`,
		`{"sense":"rail","progression":["2"]}`, `{"sense":"rail","progression":["3"]}`, `{"sense":"rail","progression":["4"]}`,
	})
	prompt, err := scenePrompt(p, "en", 1)
	if err != nil {
		t.Fatal(err)
	}
	recent := reviewHistory(p, nil, nil)
	if len(recent) != 3 || !strings.Contains(recent[0], "환승 결정") || !strings.Contains(prompt, "환승 결정") || strings.Contains(prompt, "unrelated") || strings.Contains(prompt, "private-practice-identifier") {
		t.Fatalf("unexpected target context %v: %s", recent, prompt)
	}
}

func TestWriterSelectsOneTransferTaskBeforeDraftCheckpoint(t *testing.T) {
	p := plan{Target: &reviewTarget{Sense: "rail", Previous: []string{"지난 기차 찾기"}, Evidence: &curriculumSense{Sense: "rail"}}}
	a := testSceneBrief(categories[0], "rail")
	other := testSceneBrief(categories[1], "rail")
	other.Goal = "대체 노선 결정"
	raw := sceneTestJSON(t, a, other)
	options, err := p.writingOptions(raw, 1)
	if err != nil || len(options) != 2 {
		t.Fatalf("options: %v %v", options, err)
	}
	prompt, err := p.writingPrompt("en", options, reviewHistory(p, options, nil))
	if err != nil || !strings.Contains(prompt, "Choose ONE") || !strings.Contains(prompt, other.Goal) || !strings.Contains(prompt, p.Target.Previous[0]) {
		t.Fatalf("missing comparison: %v %s", err, prompt)
	}
	const answer = `[{"index":1,"lines":[{"mine":true,"text":"Which train?"}]}]`
	selected, index, err := selectDialogue(answer, options)
	if err != nil || index != 1 {
		t.Fatal(index, err)
	}
	scenes := []sceneBrief{options[index]}
	if err != nil || len(scenes) != 1 || scenes[0].Goal != other.Goal {
		t.Fatal(err, scenes)
	}
	bound, err := bindDialogues(selected, "en", scenes)
	if err != nil || len(bound) != 1 || !strings.Contains(string(bound[0]), other.Goal) || strings.Contains(string(bound[0]), a.Goal) {
		t.Fatalf("bound %s %v", bound, err)
	}
	for _, bad := range []string{`[{"index":2,"lines":[]}]`, `[{"lines":[]}]`, `[{"index":1},{"index":0}]`, `[{"index":0,"note":"unknown"}]`} {
		if _, _, err := selectDialogue(bad, options); err == nil {
			t.Errorf("accepted choice %s", bad)
		}
	}
	if _, err := (plan{}).writingOptions(raw, 1); err == nil {
		t.Fatal("ordinary batch count changed")
	}
	other.Sense = "wrong"
	options, err = p.writingOptions(sceneTestJSON(t, other, a), 1)
	if err != nil || len(options) != 1 || options[0].Goal != a.Goal {
		t.Fatal("lost valid option", err)
	}
	if _, err := p.writingOptions(sceneTestJSON(t, other), 1); err == nil {
		t.Fatal("accepted wrong sense")
	}
}

func TestReviewAlternativeSurvivesOnlyOneTaskRewrite(t *testing.T) {
	for _, category := range []string{categories[0], categories[1]} {
		first, second := testSceneBrief(categories[0], "rail"), testSceneBrief(category, "rail")
		second.Goal = "도착 후 분실물 신고"
		group := pendingGroup{RunID: "orig", Target: &reviewTarget{Sense: "rail"}, Scenes: []sceneBrief{first, second}}
		const chooseSecond = `[{"index":1,"lines":[]}]`
		if _, err := group.selectOption(chooseSecond); err != nil || group.Scenes[0].Goal != second.Goal || group.Alternative.Goal != first.Goal {
			t.Fatal(group, err)
		}
		for _, task := range []bool{false, true} {
			rev := &draftRevision{Reason: "기존 과제를 반복함", ReconsiderTask: task, PreviousLines: []byte("[]")}
			payload, err := group.queueRevisions(map[string]*draftRevision{category: rev}, 1)
			if err != nil {
				t.Fatal(err)
			}
			var resumed pendingGroup
			if err := json.Unmarshal([]byte(payload), &resumed); err != nil {
				t.Fatal(err)
			}
			if (resumed.Alternative != nil) != task || resumed.Count != 1 {
				t.Fatalf("wrong fallback %s", payload)
			}
			if task {
				resumed.Scenes = append(resumed.Scenes, *resumed.Alternative)
				resumed.Alternative = nil
				resumed.Rewritten = true
				if _, err := resumed.selectOption(chooseSecond); err != nil || resumed.Scenes[0].Goal != first.Goal || resumed.Alternative != nil || resumed.Revisions[first.Category] == nil || len(resumed.Revisions) != 1 {
					t.Fatal(resumed, err)
				}
			}
		}
	}
}

func TestTaskHistorySurvivesCategoryChangesAndResume(t *testing.T) {
	raw := []string{`{"goal":"계획 변경","learnerRole":"고객","partnerRole":"직원","progression":["직원이 제약을 알림","고객이 대안을 결정"],"practiceId":"private-practice-identifier"}`}
	p := plan{recentTasks: taskExamples(raw, 4)}
	prompt, err := scenePrompt(p, "ja", 1)
	if err != nil || !strings.Contains(prompt, "고객이 대안을 결정") || strings.Contains(prompt, "private-practice-identifier") {
		t.Fatal(err, prompt)
	}
	resumed := (pendingGroup{Version: 2}).restore(p)
	history := reviewHistory(resumed, []sceneBrief{{Category: "교통"}}, nil)
	if len(history) != 1 || !strings.Contains(history[0], "직원이 제약을 알림") {
		t.Fatal(history)
	}
}

func TestResumeUsesCurrentCollectionForSameTarget(t *testing.T) {
	old := &reviewTarget{Sense: "a", Lemma: "b", Priority: true, PriorTasks: []string{"old"}}
	current := &reviewTarget{Sense: "a", Lemma: "b", Previous: []string{"collected"}, PriorTasks: []string{"new"}}
	p := (pendingGroup{Target: old}).restore(plan{Target: current, seen: map[string]bool{"new": true}})
	if !p.Target.Priority || !p.seen["new"] || p.Target.Previous[0] != "collected" || p.Target.PriorTasks[0] != "new" || old.PriorTasks[0] != "old" {
		t.Fatalf("stale or mutated target %+v", p.Target)
	}
}

func TestPlanningResolvesCategoryReferencesBeforeDrafting(t *testing.T) {
	p := plan{UnreadByCategory: map[string]int{categories[0]: 4}}
	labels := p.labels(2)
	left, right := testSceneBrief(labels[1], ""), testSceneBrief(labels[0], "")
	right.Goal = "환승 방법 문의"
	raw := sceneTestJSON(t, left, right)
	for i, label := range labels {
		raw = strings.Replace(raw, `"category":"`+label+`"`, fmt.Sprintf(`"categoryIndex":%d`, i), 1)
	}
	got, err := parseScenes(raw, p, 2)
	if err != nil || got[0].Category != labels[1] || got[1].Category != labels[0] {
		t.Fatal(got, err)
	}
	write, err := p.writingPrompt("ja", got, nil)
	if err != nil || strings.Contains(write, "categoryIndex") || !strings.Contains(write, labels[1]) {
		t.Fatal(err, write)
	}
	for _, bad := range []string{"null", "-1", "2", "0", `1,"category":"교통"`, `"1"`} {
		if _, err := parseScenes(strings.Replace(raw, `"categoryIndex":1`, `"categoryIndex":`+bad, 1), p, 2); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
