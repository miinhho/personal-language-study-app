package importer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestLegacyJapaneseReadingOnImportAndEnrichment(t *testing.T) {
	db := lessontest.Lexicon(t)
	if _, err := db.Exec(`INSERT INTO senses VALUES('week','ja','来週','next week','らいしゅう');
		INSERT INTO forms(lemma,reading,sense,ordinal) VALUES ('来週','らいしゅう','week',1)`); err != nil {
		t.Fatal(err)
	}
	const data = `{"lang":"ja","title":"다음 주","category":"일상","situation":"날짜 확인","lines":[
		{"mine":true,"text":"来週です。","reading":"らいしゅうです。","translation":"다음 주예요.","uses":[{"start":0,"end":2,"surface":"来週","lemma":"来週","sense":"week","meaning":"다음 주"}]},
		{"mine":false,"text":"はい。","reading":"はい。","translation":"네.","uses":[]}
	]}`
	p, err := Parse(t.Context(), db, strings.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	edit := lesson.FromPractice(p)
	edit.Lines[0].Chunks = []lesson.Chunk{{Surface: "来週です", Meaning: "다음 주예요"}}
	next, err := enrichedPractice(t.Context(), db, p, edit)
	if err != nil || next.Version() != wire.Version || next.Lines[0].Reading != "らいしゅうです。" {
		t.Fatalf("legacy reading changed: %+v, %v", next, err)
	}
	bad := strings.Replace(data, "らいしゅう", "らいげつ", 1)
	if _, err := Parse(t.Context(), db, strings.NewReader(bad)); err == nil || !strings.Contains(err.Error(), "lines[0].reading") {
		t.Fatalf("unexpected result: %v", err)
	}
}

func TestParsePreservesWireImport(t *testing.T) {
	lex := lessontest.Lexicon(t)
	category := lesson.Categories()[0]
	c := lessontest.Draft(category)
	p, err := c.Practice(t.Context(), lex, "en", "original", 123, category)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	imported, err := Parse(t.Context(), lex, strings.NewReader(string(raw)))
	if err != nil || imported.ID != p.ID || imported.CreatedAt != p.CreatedAt ||
		imported.Lines[0].Chunks[0] != p.Lines[0].Chunks[0] {
		t.Fatalf("import changed wire content: %+v, %v", imported, err)
	}
	for _, bad := range []string{
		strings.Replace(string(raw), `"start":6,`, "", 1),
		strings.Replace(string(raw), `"mine":false,`, "", 1),
		strings.Replace(string(raw), `"sense":"bank"`, `"sense":"train"`, 1),
		string(raw) + "{}",
	} {
		if _, err := Parse(t.Context(), lex, strings.NewReader(bad)); err == nil {
			t.Fatalf("accepted invalid import: %s", bad)
		}
	}
}

func TestParseAssignsChunkIdentityWithPractice(t *testing.T) {
	lex := lessontest.Lexicon(t)
	category := lesson.Categories()[0]
	draft := lessontest.Draft(category)
	p, err := draft.Practice(t.Context(), lex, "en", "previous", 123, category)
	if err != nil {
		t.Fatal(err)
	}
	p.ID = ""
	parse := func() (wire.Practice, error) {
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		return Parse(t.Context(), lex, bytes.NewReader(raw))
	}
	if _, err := parse(); err == nil || !strings.Contains(err.Error(), "chunks[0].sense") {
		t.Fatalf("stale chunk identity: %v", err)
	}
	for _, line := range p.Lines {
		for j := range line.Chunks {
			line.Chunks[j].Sense = ""
		}
	}
	got, err := parse()
	if err != nil {
		t.Fatal(err)
	}
	c := got.Lines[0].Chunks[0]
	if got.ID == "" || c.Sense != fmt.Sprintf("chunk:%s:0:%d:%d", got.ID, c.Start, c.End) {
		t.Fatalf("chunk %q does not belong to %q", c.Sense, got.ID)
	}
}
