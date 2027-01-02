package studytools

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/generator/review"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestCheckReviewBeforeSubmitting(t *testing.T) {
	ctx := t.Context()
	lex := lessontest.Lexicon(t)
	connect := func(s *mcp.Server) *mcp.ClientSession {
		t.Helper()
		in, out := mcp.NewInMemoryTransports()
		srv, err := s.Connect(ctx, in, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { srv.Close() })
		client, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, out, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { client.Close() })
		return client
	}
	tools, err := connect(Server(lex)).ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if tool.Name == "check_review" {
			t.Fatal("draft validation exposed outside review")
		}
	}

	input := review.Input{Lang: "en", Draft: lessontest.Draft("교통")}
	input.Draft.Lines[1].Text = "What about the trains?"
	input.Draft.Lines[1].Translation = "기차는 어때?"
	client := connect(server(lex, &input))
	check := func(raw string) reviewResult {
		t.Helper()
		res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "check_review", Arguments: map[string]string{"verdict": raw}})
		if err != nil || res.IsError || len(res.Content) != 1 {
			t.Fatal(res, err)
		}
		text, ok := res.Content[0].(*mcp.TextContent)
		var result reviewResult
		if !ok || json.Unmarshal([]byte(text.Text), &result) != nil {
			t.Fatal(res.Content[0])
		}
		return result
	}
	const valid = `{"decision":"correct","reason":"missing noun","changes":{"lines":[{"line":2,"cards":[{"surface":"trains","gloss":"rail vehicle","meaning":"기차","baseMeaning":"기차"}]}]}}`
	if bad := check(strings.Replace(valid, `,"meaning":"기차"`, "", 1)); bad.Valid || !strings.Contains(bad.Problem, "trains") {
		t.Fatal(bad)
	}
	if bad := check(strings.Replace(valid, `,"baseMeaning":"기차"`, "", 1)); bad.Valid || !strings.Contains(bad.Problem, "baseMeaning") {
		t.Fatal(bad)
	}
	if good := check(valid); !good.Valid || good.Problem != "" || len(input.Draft.Lines[1].Uses) != 0 {
		t.Fatal(good, input.Draft.Lines[1])
	}
	rewrite := check(`{"decision":"correct","reason":"specify first trains","changes":{"lines":[{"line":2,"text":"First trains?","translation":"첫 기차들 말이야?","cards":[{"surface":"First trains","meaning":"첫 기차들"}]}]}}`)
	if !rewrite.Valid || len(rewrite.Missing) != 1 || rewrite.Missing[0] != (review.WordHint{Line: 2, Start: 6, Surface: "trains", Lemma: "train"}) {
		t.Fatal(rewrite)
	}
	input.Draft.Lines[1].Uses = []lesson.Use{{Surface: "trains", Lemma: "train", Sense: "train", Meaning: "기차"}}
	removed := check(`{"decision":"correct","reason":"remove noun","changes":{"lines":[{"line":2,"cards":[{"surface":"trains","remove":true}]}]}}`)
	if !removed.Valid || len(removed.Missing) != 1 || removed.Missing[0].Surface != "trains" {
		t.Fatal(removed)
	}
	if err := lex.Close(); err != nil {
		t.Fatal(err)
	}
	down, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "check_review", Arguments: map[string]string{"verdict": valid}})
	if err != nil || !down.IsError || len(down.Content) != 1 {
		t.Fatal(down, err)
	}
	if text, ok := down.Content[0].(*mcp.TextContent); !ok || text.Text != "review validation unavailable" {
		t.Fatal("unexpected tool error", down.Content[0])
	}
}
