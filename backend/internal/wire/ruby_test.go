package wire

import (
	"encoding/json/v2"
	"strings"
	"testing"
)

func TestAlignedPracticePreservesSelections(t *testing.T) {
	var p Practice
	fixture(t, "practice-ja-v2", &p)
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	line := p.Lines[0]
	if line.ReadingFor(line.Uses[0]) != "おくる" || line.ReadingFor(line.Chunks[0]) != "いまおくる" {
		t.Fatal(line)
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Practice){
		"missing certification": func(p *Practice) { p.Lines[1].Ruby = nil },
		"half surrogate":        func(p *Practice) { p.Lines[0].Ruby[0].Start = 1 },
		"overlap":               func(p *Practice) { p.Lines[0].Ruby[1].Start = 3 },
		"past end":              func(p *Practice) { p.Lines[0].Ruby[1].End = 300 },
		"unmarked character":    func(p *Practice) { p.Lines[0].Ruby = p.Lines[0].Ruby[1:] },
		"crossed word":          func(p *Practice) { p.Lines[0].Ruby = Rubies{{3, 5, "いまおく"}} },
		"invalid label": func(p *Practice) {
			p.Lines[0].Ruby[1].Kana = "オク"
			p.Lines[0].Reading = "🚆 いまオクるね。"
		},
		"wrong reading":  func(p *Practice) { p.Lines[0].Reading = "いまおくるね。" },
		"wrong language": func(p *Practice) { p.Lang = "en" },
	} {
		t.Run(name, func(t *testing.T) {
			var bad Practice
			if err := json.Unmarshal(raw, &bad); err != nil {
				t.Fatal(err)
			}
			change(&bad)
			if bad.Validate() == nil {
				t.Fatal("accepted invalid aligned practice")
			}
		})
	}
	for _, bad := range []string{strings.Replace(string(raw), `"ruby":[]`, `"ruby":null`, 1), strings.Replace(string(raw), `"start":3,"end":4`, `"end":4`, 1)} {
		var decoded Practice
		if err := json.Unmarshal([]byte(bad), &decoded); err == nil {
			t.Fatal("accepted malformed span array", bad)
		}
	}
}
