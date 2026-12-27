package studytools

import (
	"context"
	"database/sql"

	"github.com/miinhho/personal-language-study-app/backend/internal/lexicon"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func ServeTools(ctx context.Context, db *sql.DB) error {
	return Server(db).Run(ctx, &mcp.StdioTransport{})
}

func Server(db *sql.DB) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "study", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}, Name: "lookup", Description: "Search the original surface to compare possible lemmas. Match the part of speech and definition to the sentence before choosing a canonical lemma and ID. A cue ranks candidates by similarity only. Up to 50 senses per page."},
		func(ctx context.Context, _ *mcp.CallToolRequest, q Lookup) (*mcp.CallToolResult, []Sense, error) {
			senses, err := Search(ctx, db, q)
			return nil, senses, err
		})

	mcp.AddTool(s, &mcp.Tool{Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}, Name: "situations", Description: "Find dictionary ideas for a fresh everyday situation. Use the target meaning in a new setting. Neighbors are optional clues, never substitutes or required vocabulary."},
		func(ctx context.Context, _ *mcp.CallToolRequest, q SituationQuery) (*mcp.CallToolResult, lexicon.UsageContext, error) {
			ideas, err := Suggestions(ctx, db, q)
			return nil, ideas, err
		})
	return s
}
