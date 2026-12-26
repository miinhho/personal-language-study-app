package generator

import (
	"fmt"
	"maps"
	"slices"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

type selectionRules struct {
	stock    map[string]bool
	targeted bool
}

// The same feasibility check governs repair, retry and publication. At most
// five drafts compete. Search the subsets in input order so that an early
// collision cannot hide two compatible later drafts. Ties keep planner order.
func (rules selectionRules) choose(items []wire.Practice, decisions []string, slots int) []int {
	if slots == 0 {
		slots = len(items)
	}
	var best []int
	var visit func(int, []int)
	visit = func(start int, chosen []int) {
		if len(chosen) > len(best) {
			best = slices.Clone(chosen)
		}
		for i := start; i < len(items) && len(best) < slots; i++ {
			if len(chosen)+len(items)-i <= len(best) {
				return
			}
			if decisions[i] == "" && rules.conflict(items, chosen, i) == nil {
				visit(i+1, append(chosen, i))
			}
		}
	}
	visit(0, nil)
	return best
}

func (r reviewSession) hasEnough(items []wire.Practice, decisions []string) bool {
	return r.slots > 0 && len(r.selection.choose(items, decisions, r.slots)) == r.slots
}

func (rules selectionRules) conflict(items []wire.Practice, selected []int, i int) error {
	p := items[i]
	used := maps.Clone(rules.stock)
	if used == nil {
		used = make(map[string]bool)
	}
	for _, j := range selected {
		q := items[j]
		if p.Category == q.Category {
			return fmt.Errorf("repeated edited category %q", p.Category)
		}
		if situationKey(p.Situation) == situationKey(q.Situation) {
			return fmt.Errorf("repeated edited situation %q", p.Situation)
		}
		for _, sense := range focusSenses(q) {
			used[sense] = true
		}
	}
	if !rules.targeted {
		return requireNewSense(p, used)
	}
	return nil
}
