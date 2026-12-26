package generator

import (
	"encoding/json"
	"strings"
	"testing"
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
	for _, bad := range []string{
		`[{"index":0,"lines":[]},{"index":0,"lines":[]}]`,
		`[{"index":0,"lines":[]},{"index":2,"lines":[]}]`,
		`[{"index":0,"lines":[]},{"lines":[]}]`,
		`[{"index":0,"lines":[]},{"index":1,"category":"교통","lines":[]}]`,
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
