package generator

import (
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/studytools"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestLookupTools(t *testing.T) {
	ctx := t.Context()
	lex := lexicon(t)
	if _, err := lex.Exec("DELETE FROM senses"); err == nil {
		t.Fatal("writable lexicon")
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
		{"lookup", studytools.Lookup{Lang: "en", Lemma: "train"}, "teach"},
		{"lookup", studytools.Lookup{Lang: "en", RelatedTo: "rail"}, "streetcar"},
		{"situations", map[string]string{"lang": "en", "sense": "rail"}, "streetcar"},
		{"situations", map[string]string{"lang": "en", "sense": "rail"}, "last train"},
	} {
		res, err := c.CallTool(ctx, &mcp.CallToolParams{Name: test.name, Arguments: test.args})
		if err != nil {
			t.Fatal(err)
		}
		if res.IsError || len(res.Content) == 0 || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, test.want) {
			t.Fatalf("tool %s: %#v", test.name, res)
		}
	}
}

func TestSuggestions(t *testing.T) {
	ctx := t.Context()
	db := lexicon(t)
	idea, err := studytools.Suggestions(ctx, db, studytools.SituationQuery{Lang: "en", Sense: "rail"})
	if err != nil || idea.Target.ID != "rail" || idea.SynsetExample != "last train" || len(idea.Neighbors) != 1 || idea.Neighbors[0].Gloss != "streetcar" {
		t.Fatalf("focused suggestions: %v %v", idea, err)
	}
	for _, id := range []string{"rail", ""} {
		if _, err := studytools.Suggestions(ctx, db, studytools.SituationQuery{Lang: "ja", Sense: id}); err == nil {
			t.Fatalf("accepted missing or cross-language id %q", id)
		}
	}
	hits, err := studytools.Search(ctx, db, studytools.Lookup{Lang: "ja", Lemma: "急いで"})
	if err != nil || len(hits) != 1 {
		t.Fatalf("initial lookup: %v %v", hits, err)
	}
	idea, err = studytools.Suggestions(ctx, db, studytools.SituationQuery{Lang: "ja", Sense: hits[0].ID})
	if err != nil || idea.Target.Reading != "いそぐ" || idea.RegisterNote != "informal" || idea.SynsetExample != "" {
		t.Fatalf("mixed usage contexts: %v %v", idea, err)
	}
}

func TestCueWithoutEmbeddings(t *testing.T) {
	hits, err := studytools.Search(t.Context(), lexicon(t), studytools.Lookup{Lang: "en", Lemma: "train", Cue: "tram"})
	if err != nil || len(hits) != 2 || hits[0].ID != "rail" || hits[0].CueScore != nil {
		t.Fatalf("dictionary-only fallback: %v %v", hits, err)
	}
}
