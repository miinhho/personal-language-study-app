package generator

import (
	"bufio"
	"crypto/sha256"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// Targets are recorded before showing reviewers any translations or cards.
// A containing phrase isn't the same selection, even when it covers every word.
type collectionTarget struct {
	Sample  string `json:"sample"`
	Line    *int   `json:"line"`
	Surface string `json:"surface"`
}

func exactSelection(l wire.Line, surface string) (bool, error) {
	start, end, err := lesson.QuoteRange(l.Text, surface, nil)
	if err != nil {
		return false, err
	}
	for _, uses := range [][]wire.Usage{l.Uses, l.Chunks} {
		for _, u := range uses {
			if u.Start == start && u.End == end && u.Surface == surface {
				return true, nil
			}
		}
	}
	return false, nil
}

func TestExactSelectionCountsOnlyTheRequestedRange(t *testing.T) {
	l := wire.Line{Text: "🚉 Go home", Chunks: []wire.Usage{{Surface: "Go home", Start: 3, End: 10}}}
	if ok, err := exactSelection(l, "Go home"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if ok, err := exactSelection(l, "home"); ok || err != nil {
		t.Fatal(ok, err)
	}
	l.Uses = []wire.Usage{{Surface: "home", Start: 6, End: 10}}
	if ok, err := exactSelection(l, "home"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if _, err := exactSelection(wire.Line{Text: "Go, Go"}, "Go"); err == nil {
		t.Fatal("ambiguous occurrence")
	}
}

func readAuditRows[T any](t *testing.T, path string, consume func(T)) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		var row T
		if err := json.Unmarshal(s.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		consume(row)
	}
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
}

func TestFrozenSelections(t *testing.T) {
	dir := os.Getenv("STUDY_COLLECTION_AUDIT")
	if dir == "" {
		t.Skip("set STUDY_COLLECTION_AUDIT to a private directory with raw.jsonl and picks.jsonl")
	}
	practices := map[string]wire.Practice{}
	readAuditRows(t, filepath.Join(dir, "raw.jsonl"), func(p wire.Practice) {
		if err := p.Validate(); err != nil {
			t.Fatal(err)
		}
		id := fmt.Sprintf("%x", sha256.Sum256([]byte(p.ID)))[:10]
		if _, dup := practices[id]; dup {
			t.Fatalf("duplicate sample %s", id)
		}
		practices[id] = p
	})
	type target struct {
		sample  string
		line    int
		surface string
	}
	seen := map[target]bool{}
	// Each dialogue contributes observations for both roles. A short
	// or one-sided picks file must never stand in for the full evaluation.
	roles := map[string]map[bool]bool{}
	hits := 0
	readAuditRows(t, filepath.Join(dir, "picks.jsonl"), func(q collectionTarget) {
		p, ok := practices[q.Sample]
		if !ok || q.Line == nil || *q.Line < 0 || *q.Line >= len(p.Lines) || q.Surface == "" {
			t.Fatalf("invalid target %+v", q)
		}
		key := target{q.Sample, *q.Line, q.Surface}
		if seen[key] {
			t.Fatalf("duplicate target %v", key)
		}
		seen[key] = true
		if roles[key.sample] == nil {
			roles[key.sample] = map[bool]bool{}
		}
		roles[key.sample][p.Lines[key.line].Mine] = true
		hit, err := exactSelection(p.Lines[key.line], key.surface)
		if err != nil {
			t.Fatalf("%v: %v", key, err)
		}
		if !hit {
			t.Errorf("missing exact range %v", key)
			return
		}
		hits++
	})
	if len(seen) == 0 {
		t.Fatal("empty target set")
	}
	for sample := range practices {
		if len(roles[sample]) != 2 {
			t.Errorf("%s: select at least one expression from each speaker", sample)
		}
	}
	t.Logf("exact selections %d/%d across %d practices", hits, len(seen), len(practices))
}
