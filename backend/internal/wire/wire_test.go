package wire

import (
	"encoding/json"
	"os"
	"testing"
)

func fixture(t *testing.T, name string, dst any) {
	t.Helper()
	data, err := os.ReadFile("../../../contracts/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, dst); err != nil {
		t.Fatal(err)
	}
}

func TestV1(t *testing.T) {
	for _, name := range []string{"practice", "practice-ja"} {
		var p Practice
		fixture(t, name, &p)
		if err := p.Validate(); err != nil {
			t.Fatal(err)
		}
		line := &p.Lines[0]
		u := line.Uses[0]
		line.Uses = append(line.Uses, u)
		if p.Validate() == nil {
			t.Fatal("accepted ambiguous selection")
		}
		line.Uses = []Usage{u}
		line.Uses[0].Start--
		line.Uses[0].End--
		if p.Validate() == nil {
			t.Fatal("accepted code point index")
		}
		u.Start, u.End, u.Surface = 0, 1, "�"
		line.Uses = []Usage{u}
		if p.Validate() == nil {
			t.Fatal("accepted a split surrogate as a replacement character")
		}
	}
	var e Event
	fixture(t, "event", &e)
	if err := e.Validate(); err != nil {
		t.Fatal(err)
	}
	e.Progress = nil
	if e.Validate() == nil {
		t.Fatal("missing progress")
	}
}
