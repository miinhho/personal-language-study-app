package wire

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestGenerationEventStream(t *testing.T) {
	var event Event
	fixture(t, "generation", &event)
	check := func(valid bool) {
		t.Helper()
		b, err := jsonv2.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		got, err := DecodeEvent(b)
		if err == nil {
			err = got.Validate()
		}
		if valid != (err == nil) {
			t.Fatalf("event %s: %v", b, err)
		}
	}
	check(true)
	event.Sequence = new(int64(1))
	check(false)
	event.Stream = new(strings.Repeat("d", 32))
	check(true)
	event.Sequence = new(int64(0))
	check(false)
	event.Sequence = nil
	check(false)
	event.Stream = new("bad")
	event.Sequence = new(int64(1))
	check(false)
}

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

func TestCompletionTimeBelongsToTheExplicitAction(t *testing.T) {
	var e Event
	fixture(t, "completion", &e)
	if err := e.Validate(); err != nil || e.Progress.CompletedAt == nil {
		t.Fatalf("invalid completion: %+v, %v", e.Progress, err)
	}
	e.At++
	if e.Validate() == nil {
		t.Fatal("accepted a completion action with a different timestamp")
	}
	e.Kind = "open"
	e.Progress.LastAt = new(e.At)
	if err := e.Validate(); err != nil {
		t.Fatalf("reopening with the original completion time: %v", err)
	}
	e.Kind = "bookmark"
	e.Progress.FirstAt, e.Progress.LastAt = nil, nil
	if e.Validate() == nil {
		t.Fatal("completed snapshot without an opening")
	}
	e.Kind, e.Progress.CompletedAt = "completion", nil
	if e.Validate() == nil {
		t.Fatal("undo without an opening")
	}
}

func TestContextualChunks(t *testing.T) {
	var p Practice
	fixture(t, "practice", &p)
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*Usage){
		func(c *Usage) { c.Sense = "en:arrive" },
		func(c *Usage) { c.Lemma = "make it" },
		func(c *Usage) { c.Meaning = "can we make it" },
		func(c *Usage) { c.Start = 1; c.Sense = "chunk:en-train:0:1:17" },
		func(c *Usage) {
			c.Start = 10
			c.Surface = "make it"
			c.Lemma = "make it"
			c.Sense = "chunk:en-train:0:10:17"
		},
	} {
		q := p
		q.Lines = append([]Line(nil), p.Lines...)
		q.Lines[0].Chunks = append([]Usage(nil), p.Lines[0].Chunks...)
		mutate(&q.Lines[0].Chunks[0])
		if q.Validate() == nil {
			t.Fatalf("accepted invalid chunk: %+v", q.Lines[0].Chunks[0])
		}
	}
	q := p
	q.Lines = append([]Line(nil), p.Lines...)
	q.Lines[0].Chunks = append(append([]Usage(nil), p.Lines[0].Chunks...), p.Lines[0].Chunks[0])
	if q.Validate() == nil {
		t.Fatal("accepted duplicate chunk")
	}
	q.Lines[0].Chunks = []Usage{p.Lines[0].Chunks[1], p.Lines[0].Chunks[0], p.Lines[0].Chunks[2]}
	if q.Validate() == nil {
		t.Fatal("accepted incorrect order for nested chunks")
	}
	q.Lines[0].Chunks = append([]Usage(nil), p.Lines[0].Chunks...)
	for i := range 6 {
		q.Lines[0].Chunks = append(q.Lines[0].Chunks, p.Lines[0].Chunks[i%3])
	}
	if q.Validate() == nil {
		t.Fatal("accepted more than eight chunks")
	}
}

func TestFolderChangesAreIndividualOperations(t *testing.T) {
	base := Event{ID: "event", Lang: "en", At: 1, Day: "2026-12-27"}
	for _, tc := range []struct {
		event Event
		valid bool
	}{
		{Event{Kind: "folder", Folder: &Folder{ID: "f", Name: "여행", WordIDs: []string{}}}, true},
		{Event{Kind: "folder", Folder: &Folder{ID: "f", Name: "여행", WordIDs: []string{"w"}}}, true},
		{Event{Kind: "folder", Folder: &Folder{ID: "f", Name: "여행", WordIDs: []string{"w", "x"}}}, false},
		{Event{Kind: "folder", Folder: &Folder{ID: "f", Name: "여행"}}, false},
		{Event{Kind: "deleteFolder", FolderID: "f"}, true},
		{Event{Kind: "deleteFolder", Folder: &Folder{ID: "f", Name: "여행", WordIDs: []string{}}}, false},
		{Event{Kind: "addMember", FolderID: "f", WordID: "w"}, true},
		{Event{Kind: "removeMember", FolderID: "f", WordID: "w"}, true},
		{Event{Kind: "addMember", FolderID: "f"}, false},
		{Event{Kind: "removeMember", WordID: "w"}, false},
		{Event{Kind: "addMember", FolderID: "f", WordID: "w", Folder: &Folder{ID: "f"}}, false},
	} {
		e := tc.event
		e.ID, e.Lang, e.At, e.Day = base.ID, base.Lang, base.At, base.Day
		if err := e.Validate(); (err == nil) != tc.valid {
			t.Errorf("%+v valid=%v: %v", e, tc.valid, err)
		}
	}
}

func TestDictionaryUsesCannotImpersonateManualSelections(t *testing.T) {
	var p Practice
	fixture(t, "practice", &p)
	for _, sense := range []string{"manual:en-train:0:10:17", "chunk:en-train:0:10:17"} {
		p.Lines[0].Uses[0].Sense = sense
		if p.Validate() == nil {
			t.Fatalf("accepted reserved sense %q", sense)
		}
	}
}

func TestFirestoreDocumentIDs(t *testing.T) {
	var p Practice
	var e Event
	fixture(t, "practice-ja", &p)
	fixture(t, "event", &e)
	for _, id := range []string{"___", "__train_", "train__", strings.Repeat("x", 128)} {
		p.ID, e.ID, e.PracticeID, e.Progress.PracticeID = id, id, id, id
		if p.Validate() != nil || e.Validate() != nil {
			t.Fatalf("rejected valid document ID %q", id)
		}
	}
	for _, id := range []string{"____", "__train__", "__id42__", strings.Repeat("x", 129)} {
		p.ID, e.ID, e.PracticeID, e.Progress.PracticeID = id, id, "train", "train"
		if p.Validate() == nil || e.Validate() == nil {
			t.Fatalf("accepted invalid document ID %q", id)
		}
		e.ID, e.PracticeID, e.Progress.PracticeID = "open", id, id
		if e.Validate() == nil {
			t.Fatalf("accepted invalid practice reference %q", id)
		}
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

func TestProgressDefaultsToStart(t *testing.T) {
	e, err := DecodeEvent([]byte(`{"id":"pos","kind":"position","lang":"en","at":1780000000000,
		"day":"2026-05-28","practiceId":"train","progress":{"practiceId":"train"}}`))
	if err != nil || e.Validate() != nil || e.Progress.Line != 0 || e.Progress.Offset != 0 {
		t.Fatalf("invalid default playback position: %+v, %v", e.Progress, err)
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

func TestMemoryPhase(t *testing.T) {
	var collect, grade Event
	fixture(t, "collect-ja", &collect)
	fixture(t, "grade-ja", &grade)
	for _, tc := range []struct {
		phase   string
		ratings []int
	}{
		{"NEW", []int{0}},
		{"LEARNING_1", []int{1, 2}},
		{"LEARNING_2", []int{2, 3}},
		{"RELEARNING", []int{1, 2}},
		{"REVIEW", []int{2, 3, 4}},
		{"", nil},
		{"UNKNOWN", nil},
	} {
		for rating := 0; rating <= 4; rating++ {
			e := grade
			if rating == 0 {
				e = collect
			}
			e.Memory.Phase = &tc.phase
			e.Memory.Rating, e.Rating = rating, rating
			if err := e.Validate(); (err == nil) != slices.Contains(tc.ratings, rating) {
				t.Errorf("phase %q rating %d: %v", tc.phase, rating, err)
			}
		}
	}
}

func TestGenerationSettings(t *testing.T) {
	var fixtureEvent Event
	fixture(t, "generation", &fixtureEvent)
	if err := fixtureEvent.Validate(); err != nil || fixtureEvent.Generation == nil ||
		fixtureEvent.Generation.Daily != 0 || fixtureEvent.Generation.UnreadLimit != 20 {
		t.Fatalf("invalid fixture: %+v, %v", fixtureEvent, err)
	}
	const prefix = `{"id":"settings","kind":"generation","lang":"en","at":1798156800000,"day":"2026-12-25","generation":`
	for _, settings := range []string{
		`{"daily":0,"unreadLimit":1}`,
		`{"daily":10,"unreadLimit":100}`,
	} {
		e, err := DecodeEvent([]byte(prefix + settings + "}"))
		if err != nil || e.Validate() != nil {
			t.Fatalf("rejected %s: %v, %v", settings, err, e.Validate())
		}
	}
	for _, tail := range []string{
		`null}`, `{}}`, `{"unreadLimit":20}}`, `{"daily":0}}`,
		`{"daily":null,"unreadLimit":20}}`, `{"daily":0,"unreadLimit":null}}`,
		`{"daily":-1,"unreadLimit":20}}`, `{"daily":11,"unreadLimit":20}}`,
		`{"daily":1,"unreadLimit":0}}`, `{"daily":1,"unreadLimit":101}}`,
		`{"daily":1.5,"unreadLimit":20}}`, `{"daily":0,"unreadLimit":20,"extra":0}}`,
		`{"daily":0,"daily":1,"unreadLimit":20}}`,
		`{"Daily":0,"unreadLimit":20}}`,
		`{"daily":0,"unreadLimit":20},"rating":0}`,
		`{"daily":0,"unreadLimit":20},"practiceId":""}`,
		`{"daily":0,"unreadLimit":20},"progress":null}`,
	} {
		e, err := DecodeEvent([]byte(prefix + tail))
		if err == nil && e.Validate() == nil {
			t.Fatalf("accepted invalid generation event: %s", tail)
		}
	}
	e := fixtureEvent
	e.Kind, e.PracticeID, e.Progress = "position", "p", &Progress{PracticeID: "p"}
	if e.Validate() == nil {
		t.Fatal("accepted generation settings on another event")
	}
	e = fixtureEvent
	e.Progress = &Progress{}
	if e.Validate() == nil {
		t.Fatal("accepted unrelated progress on generation event")
	}
}

func TestSourceBaseMeaningRejectsExplicitEmptyString(t *testing.T) {
	var e Event
	fixture(t, "collect-ja", &e)
	data, err := jsonv2.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		value string
		valid bool
	}{{"null", true}, {`"씻다"`, true}, {`""`, false}, {`" "`, false}} {
		input := strings.Replace(string(data), `"usage":{`, `"usage":{"baseMeaning":`+tc.value+",", 1)
		if _, err := DecodeEvent([]byte(input)); (err == nil) != tc.valid {
			t.Errorf("%s: %v", tc.value, err)
		}
	}
}

func TestKanjiMeaningRequiresString(t *testing.T) {
	var e Event
	fixture(t, "collect-kanji", &e)
	e.Kanji.Meaning = ""
	raw, err := jsonv2.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	for _, replacement := range []string{"", `,"meaning":null`, `,"meaning":" "`} {
		bad := strings.Replace(string(raw), `,"meaning":""`, replacement, 1)
		if decoded, err := DecodeEvent([]byte(bad)); err == nil && decoded.Validate() == nil {
			t.Errorf("accepted invalid kanji field %q", replacement)
		}
	}
}
