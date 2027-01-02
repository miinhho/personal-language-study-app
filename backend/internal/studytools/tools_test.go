package studytools_test

import (
	"encoding/json"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
	"github.com/miinhho/personal-language-study-app/backend/internal/lexicon"
	"github.com/miinhho/personal-language-study-app/backend/internal/studytools"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestLookupTools(t *testing.T) {
	ctx := t.Context()
	lex := lessontest.Lexicon(t)
	if _, err := lex.Exec(`INSERT INTO senses VALUES(11,'rail','en','railway','railroad',''),
		(12,'train-v','en','train','instruct','');
		INSERT INTO forms VALUES('trains','',12,0);
		INSERT INTO usage_hints VALUES(12,'verb','',''), (11,'noun','','');
		INSERT INTO relation_kinds VALUES(1,'related'); INSERT INTO relations VALUES(2,11,1,16777216)`); err != nil {
		t.Fatal(err)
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
	}{
		{"lookup", studytools.Lookup{Lang: "en", Lemma: "trains"}},
		{"situations", studytools.SituationQuery{Lang: "en", Sense: "train"}},
	} {
		res, err := c.CallTool(ctx, &mcp.CallToolParams{Name: test.name, Arguments: test.args})
		if err != nil {
			t.Fatal(err)
		}
		if res.IsError || len(res.Content) == 0 {
			t.Fatalf("tool %s: %#v", test.name, res)
		}
		content, ok := res.Content[0].(*mcp.TextContent)
		if !ok {
			t.Fatalf("tool %s: %#v", test.name, res)
		}
		if test.name == "lookup" {
			var hits []lexicon.Sense
			if err := json.Unmarshal([]byte(content.Text), &hits); err != nil || len(hits) != 2 ||
				hits[0].ID != "train" || hits[0].Lemma != "train" || hits[0].Gloss != "rail vehicle" || hits[0].PartOfSpeech != "noun" ||
				hits[1].ID != "train-v" || hits[1].PartOfSpeech != "verb" {
				t.Fatal(content.Text, err)
			}
		} else {
			var item lexicon.UsageContext
			if err := json.Unmarshal([]byte(content.Text), &item); err != nil || item.Target.ID != "train" || item.Target.PartOfSpeech != "noun" ||
				len(item.Neighbors) != 1 || item.Neighbors[0].ID != "rail" || item.Neighbors[0].Relation != "related" ||
				item.Neighbors[0].PartOfSpeech != "noun" {
				t.Fatal(content.Text, err)
			}
		}
	}
}

func TestSuggestions(t *testing.T) {
	ctx := t.Context()
	db := lessontest.LocalLexicon(t)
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

func TestCueWithoutMatchingSense(t *testing.T) {
	ctx := t.Context()
	db := lessontest.Lexicon(t)
	base, err := studytools.Search(ctx, db, studytools.Lookup{Lang: "en", Lemma: "train"})
	if err != nil || len(base) == 0 {
		t.Fatalf("lookup: %v %v", base, err)
	}
	hits, err := studytools.Search(ctx, db, studytools.Lookup{Lang: "en", Lemma: "train", Cue: "nonexistentcueword"})
	if err != nil || len(hits) != len(base) || hits[0].ID != base[0].ID || hits[0].CueScore != nil {
		t.Fatalf("dictionary-only fallback: %v %v", hits, err)
	}
}
