package generator

import (
	"slices"
	"strings"
	"testing"
)

// Same title, situation, category and planned objective. Only the learner's
// observed action changes. The next allocation must differ before drafting.
func TestPerformedActionFeedsNextAssignment(t *testing.T) {
	for _, act := range []string{"seek", "negotiate"} {
		run := StockSource{}.session(nil, "en", "run")
		items := releaseFixtures(1)
		items[0].ID = "p"
		items[0].Lines[2].Mine = true
		run.assigned["p"] = testSceneBrief("교통", "")
		verdict := strings.Replace(releaseApproval(1), `"index":0`, `"index":0,"performed":{"act":"`+act+`","line":2}`, 1)
		if _, _, err := decodeRelease(verdict, items, run.performed); err != nil {
			t.Fatal(err)
		}
		observed := run.performed["p"]
		if observed == nil || observed.Act != act || observed.Move != "승강장을 묻는다." || observed.Result != "승강장 번호를 답한다." {
			t.Fatal(observed)
		}
		prior := taskExamples([]string{run.published(items)["p"]}, 1)
		if len(prior) != 1 || !strings.Contains(prior[0], observed.Result) {
			t.Fatal(prior)
		}
		p := plan{coverage: []string{"explain", "relate", "commit", "repair", observed.Act}}
		want := "seek"
		if act == "seek" {
			want = "negotiate"
		}
		prompt, err := scenePrompt(p, "en", 1)
		if err != nil || !strings.Contains(prompt, `"practiceGoals":["`+want+`"]`) {
			t.Fatal(prompt, err)
		}
	}
}

func TestDoNotInferCoverageFromPartnerOrMissingEvidence(t *testing.T) {
	items := releaseFixtures(1)
	items[0].Lines[2].Mine = true
	for _, obj := range []string{`{"act":"seek","line":0}`, `{"act":"seek","line":4}`, `{"act":"seek"}`, `{"act":"something","line":2}`, `null`} {
		tasks := map[string]*performedTask{}
		raw := strings.Replace(releaseApproval(1), `"index":0`, `"index":0,"performed":`+obj, 1)
		reasons, _, err := decodeRelease(raw, items, tasks)
		if err != nil || reasons[0] != "" || tasks[""] != nil {
			t.Fatal(obj, reasons, err, tasks)
		}
	}
}

func TestCoverageBalancesAcrossRefills(t *testing.T) {
	var history []string
	for range 12 {
		goals := allocateActs(history, 3)
		if len(goals) != 3 || goals[0] == goals[1] || goals[0] == goals[2] || goals[1] == goals[2] {
			t.Fatal(goals)
		}
		history = append(goals, history...)
	}
	for _, act := range learnerActs {
		count := 0
		for _, a := range history {
			if a == act {
				count++
			}
		}
		if count != 6 {
			t.Fatal(history)
		}
	}
	if !slices.Equal(allocateActs([]string{"seek", "explain", "relate", "commit", "negotiate", "repair"}, 2), []string{"repair", "negotiate"}) {
		t.Fatal("ignored recency")
	}
}

func TestSkewedHistoryStillOffersDifferentActionsWithinBatch(t *testing.T) {
	var history []string
	for range 4 {
		history = append(history, learnerActs[1:]...)
	}
	got := allocateActs(history, 3)
	if got[0] != "explain" || got[1] == got[0] || got[2] == got[0] || got[2] == got[1] {
		t.Fatal(got)
	}
}
