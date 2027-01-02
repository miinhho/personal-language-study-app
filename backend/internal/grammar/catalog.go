// Package grammar resolves immutable textbook editions independently of
// published dialogues and the learner's recommendation history.
package grammar

import (
	_ "embed"
	"encoding/json/v2"
	"fmt"
	"strings"
	"sync"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

//go:embed resources/textbook.json
var textbook []byte

var catalog = sync.OnceValues(func() (map[string]wire.Practice, error) {
	var book struct {
		Chapters []struct {
			Lessons []struct {
				Practice wire.Practice `json:"practice"`
			} `json:"lessons"`
		} `json:"chapters"`
	}
	if err := json.Unmarshal(textbook, &book); err != nil {
		return nil, err
	}
	result := make(map[string]wire.Practice)
	for _, chapter := range book.Chapters {
		for _, lesson := range chapter.Lessons {
			p := lesson.Practice
			if p.Lang != "ja" || !strings.HasPrefix(p.ID, "grammar_") || result[p.ID].ID != "" {
				return nil, fmt.Errorf("invalid grammar ID %q", p.ID)
			}
			if err := p.Validate(); err != nil {
				return nil, fmt.Errorf("grammar %s: %w", p.ID, err)
			}
			result[p.ID] = p
		}
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("empty textbook")
	}
	return result, nil
})

func Lookup(id string) (wire.Practice, error) {
	if !strings.HasPrefix(id, "grammar_") {
		return wire.Practice{}, nil
	}
	lessons, err := catalog()
	return lessons[id], err
}
