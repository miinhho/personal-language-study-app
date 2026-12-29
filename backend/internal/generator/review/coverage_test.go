package review

import (
	"slices"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestMissingWordsInsideLargerCards(t *testing.T) {
	lines := []wire.Line{{Text: "🚆荷物を預けてもいいですか？", Chunks: []wire.Usage{{Start: 2, End: 14}}}}
	hints, err := missingWords(t.Context(), nil, "ja", lines)
	if err != nil || !slices.Contains(hints, missingWord{1, 2, "荷物", "荷物"}) || !slices.Contains(hints, missingWord{1, 5, "預け", "預ける"}) {
		t.Fatal(hints, err)
	}
	lines = []wire.Line{{Text: "🚆 Two trains, three trains.", Uses: []wire.Usage{{Start: 7, End: 13}}, Chunks: []wire.Usage{{Start: 15, End: 27}}}}
	hints, err = missingWords(t.Context(), lessontest.Lexicon(t), "en", lines)
	if err != nil || !slices.Contains(hints, missingWord{1, 21, "trains", "train"}) || slices.Contains(hints, missingWord{1, 7, "trains", "train"}) {
		t.Fatal(hints, err)
	}
}
