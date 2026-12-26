package generator

import (
	"database/sql"
	"os"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/studytools"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func toolLexicon(t *testing.T) *sql.DB {
	t.Helper()
	path := os.Getenv("STUDY_LOOKUP_DB")
	if path == "" {
		t.Skip("set STUDY_LOOKUP_DB to the local lexicon")
	}
	db, err := database.OpenLexicon(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestLookupTools(t *testing.T) {
	ctx := t.Context()
	lex := toolLexicon(t)
	if _, err := lex.Exec("DELETE FROM senses"); err == nil {
		t.Fatal("writable lexicon")
	}
	hits, err := studytools.Search(ctx, lex, studytools.Lookup{Lang: "en", Lemma: "train"})
	if err != nil || len(hits) == 0 {
		t.Fatalf("train lookup: %v %v", hits, err)
	}
	in, out := mcp.NewInMemoryTransports()
	srv, err := studytools.Server(lex).Connect(ctx, in, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	c, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, out, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for _, test := range []struct {
		name string
		args any
		want string
	}{
		{"lookup", studytools.Lookup{Lang: "en", Lemma: "train"}, hits[0].ID},
		{"situations", studytools.SituationQuery{Lang: "en", Sense: hits[0].ID}, hits[0].ID},
	} {
		res, err := c.CallTool(ctx, &mcp.CallToolParams{Name: test.name, Arguments: test.args})
		if err != nil {
			t.Fatal(err)
		}
		if res.IsError || len(res.Content) == 0 {
			t.Fatalf("tool %s: %#v", test.name, res)
		}
		content, ok := res.Content[0].(*mcp.TextContent)
		if !ok || !strings.Contains(content.Text, test.want) {
			t.Fatalf("tool %s: %#v", test.name, res)
		}
	}
}

func TestSuggestions(t *testing.T) {
	ctx := t.Context()
	db := toolLexicon(t)
	hits, err := studytools.Search(ctx, db, studytools.Lookup{Lang: "ja", Lemma: "急いで"})
	if err != nil || len(hits) == 0 {
		t.Fatalf("inflected lookup: %v %v", hits, err)
	}
	idea, err := studytools.Suggestions(ctx, db, studytools.SituationQuery{Lang: "ja", Sense: hits[0].ID})
	if err != nil || idea.Target.ID != hits[0].ID || idea.Target.Reading == "" {
		t.Fatalf("suggestions: %v %v", idea, err)
	}
	if _, err := studytools.Suggestions(ctx, db, studytools.SituationQuery{Lang: "en", Sense: hits[0].ID}); err == nil {
		t.Fatal("accepted cross-language sense")
	}
	if _, err := studytools.Suggestions(ctx, db, studytools.SituationQuery{Lang: "ja"}); err == nil {
		t.Fatal("accepted empty sense")
	}
}

func TestCueWithoutEmbeddings(t *testing.T) {
	ctx := t.Context()
	db := toolLexicon(t)
	base, err := studytools.Search(ctx, db, studytools.Lookup{Lang: "en", Lemma: "train"})
	if err != nil || len(base) == 0 {
		t.Fatalf("lookup: %v %v", base, err)
	}
	hits, err := studytools.Search(ctx, db, studytools.Lookup{Lang: "en", Lemma: "train", Cue: "nonexistentcueword"})
	if err != nil || len(hits) != len(base) || hits[0].ID != base[0].ID || hits[0].CueScore != nil {
		t.Fatalf("dictionary-only fallback: %v %v", hits, err)
	}
}
