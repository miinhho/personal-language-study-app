package importer

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
)

func TestParseRejectsInconsistentJapaneseReading(t *testing.T) {
	db := lessontest.Lexicon(t)
	if _, err := db.Exec(`ALTER TABLE forms ADD COLUMN reading TEXT;
		INSERT INTO forms(lemma,reading,sense,ordinal) VALUES ('来週','らいしゅう','arrive',1)`); err != nil {
		t.Fatal(err)
	}
	const data = `{"lang":"ja","title":"다음 주","lines":[
		{"mine":true,"text":"来週です。","reading":"らいげつです。","translation":"다음 주예요.","uses":[]},
		{"mine":false,"text":"はい。","reading":"はい。","translation":"네.","uses":[]}
	]}`
	if _, err := Parse(t.Context(), db, strings.NewReader(data), ""); err == nil || !strings.Contains(err.Error(), "lines[0].reading") {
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
	imported, err := Parse(t.Context(), lex, strings.NewReader(string(raw)), "")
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
		if _, err := Parse(t.Context(), lex, strings.NewReader(bad), ""); err == nil {
			t.Fatalf("accepted invalid import: %s", bad)
		}
	}
	if _, err := Parse(t.Context(), lex, strings.NewReader(string(raw)), "ja"); err == nil {
		t.Fatal("accepted a different requested language")
	}
}
