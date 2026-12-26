package generator

import (
	"slices"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestSelectionDoesNotLoseCapacityToEarlierConflicts(t *testing.T) {
	items := releaseFixtures(3)
	for i := range items {
		items[i].Category = categories[i]
		items[i].Situation = categories[i]
		items[i].Lines[0].Uses = []wire.Usage{{Sense: categories[i]}}
	}
	items[0].Category = items[1].Category
	items[0].Lines[0].Uses[0].Sense = categories[2]
	r := reviewSession{slots: 2}
	for _, first := range []string{"", "not approved"} {
		if got := r.selection.choose(items, []string{first, "", ""}, 2); !slices.Equal(got, []int{1, 2}) {
			t.Fatal(got)
		}
	}
	if r.hasEnough(items, []string{"", "", "incomplete"}) || r.hasEnough(items, []string{"", "needs correction", ""}) {
		t.Fatal("conflicting candidates cannot justify skipping repair")
	}
	items[1].Situation = items[2].Situation
	if r.hasEnough(items, []string{"", "", ""}) {
		t.Fatal("repeated situation counted twice")
	}
}
