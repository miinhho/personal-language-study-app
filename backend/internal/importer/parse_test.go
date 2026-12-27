package importer

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
)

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
