package wire

import (
	"encoding/json"
	"os"
	"strings"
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
		duplicate := p
		duplicate.Tags = append(duplicate.Tags, p.Tags...)
		if duplicate.Validate() == nil {
			t.Fatal("accepted duplicate tag incompatible with SQLite")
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

func TestDecodeEventMatchesSQLiteFieldNames(t *testing.T) {
	input, err := os.ReadFile("../../../contracts/event.json")
	if err != nil {
		t.Fatal(err)
	}
	e, err := DecodeEvent(input)
	if err != nil || e.Validate() != nil {
		t.Fatalf("rejected valid event: %v, %v", err, e.Validate())
	}
	for _, bad := range []string{`"Kind"`, `"kind":"bookmark","kind"`} {
		if _, err := DecodeEvent([]byte(strings.Replace(string(input), `"kind"`, bad, 1))); err == nil {
			t.Fatalf("accepted ambiguous key %s", bad)
		}
	}
}

func TestMemorySnapshots(t *testing.T) {
	var e Event
	fixture(t, "collect-ja", &e)
	if err := e.Validate(); err != nil {
		t.Fatal(err)
	}
	e.Progress = &Progress{PracticeID: e.PracticeID}
	if e.Validate() == nil {
		t.Fatal("accepted unrelated progress with collection")
	}
	e.Progress = nil
	m := e.Memory
	m.Difficulty, m.Stability, m.Rating, m.LastReview = 5, 2, 3, &e.At
	if e.Validate() == nil {
		t.Fatal("accepted reviewed memory without a due date")
	}
	m.Due = e.At + 86_400_000
	if err := e.Validate(); err != nil {
		t.Fatal("adding another source to reviewed memory:", err)
	}
	e.Kind, e.PracticeID, e.Source = "grade", "", nil
	e.Direction, e.Algorithm, e.Parameters, e.Rating = m.Direction, m.Algorithm, m.Parameters, m.Rating
	if err := e.Validate(); err != nil {
		t.Fatal(err)
	}
	e.Rating = 1
	if e.Validate() == nil {
		t.Fatal("accepted inconsistent grade")
	}
}
