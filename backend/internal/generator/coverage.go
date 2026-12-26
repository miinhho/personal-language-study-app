package generator

import (
	"cmp"
	"encoding/json"
	"slices"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// Use the same units for the planner and the independent reading of actual speech.
// These are learner actions, not scenarios, prescribed phrases or story outlines.
const actionGuide = "Learner action codes: explain (supply facts or reasons), negotiate (reconcile constraints or offer an alternative), relate (share a reaction or respond to feelings), seek (obtain information or permission), commit (choose or undertake an action), repair (resolve a misunderstanding)."

var learnerActs = []string{"explain", "negotiate", "relate", "seek", "commit", "repair"}

type performedTask struct {
	Act    string `json:"act"`
	Line   int    `json:"line"`
	Move   string `json:"move"`
	Result string `json:"result"`
}

// Optional analytics must never invalidate an otherwise sound release or
// attribute a partner's response to the learner. Reuse the checked evidence,
// not an extra model-generated account of the conversation.
func observedTask(raw json.RawMessage, p wire.Practice, turns []turnReview) *performedTask {
	var a struct {
		Act  string `json:"act"`
		Line *int   `json:"line"`
	}
	if json.Unmarshal(raw, &a) != nil || !slices.Contains(learnerActs, a.Act) || a.Line == nil {
		return nil
	}
	i := *a.Line
	if i < 0 || i >= len(p.Lines) || len(turns) != len(p.Lines) || !p.Lines[i].Mine {
		return nil
	}
	return &performedTask{a.Act, i, turns[i].Evidence, turns[len(turns)-1].Evidence}
}

// Count a practice once, whether still in stock or encountered recently.
// Reserve within the batch too. When equally represented, prefer the action
// least recently supplied. History is newest first.
func allocateActs(history []string, n int) []string {
	count, last := map[string]int{}, map[string]int{}
	for i, a := range history {
		if count[a] == 0 {
			last[a] = len(history) - i
		}
		count[a]++
	}
	order := slices.Clone(learnerActs)
	slices.SortStableFunc(order, func(x, y string) int {
		if d := cmp.Compare(count[x], count[y]); d != 0 {
			return d
		}
		return cmp.Compare(last[x], last[y])
	})
	// Offer each action once before repeating one, even if stock is skewed.
	goals := make([]string, n)
	for i := range goals {
		goals[i] = order[i%len(order)]
	}
	return goals
}
