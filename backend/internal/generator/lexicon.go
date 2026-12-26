package generator

import (
	"context"
	"database/sql"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func ServeTools(ctx context.Context, db *sql.DB) error {
	return toolServer(db).Run(ctx, &mcp.StdioTransport{})
}

func toolServer(db *sql.DB) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "study", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "lookup", Description: "Find up to 50 senses. Select by context and use the returned canonical lemma and ID, not the inflected search text."},
		func(ctx context.Context, _ *mcp.CallToolRequest, q Lookup) (*mcp.CallToolResult, []Sense, error) {
			senses, err := Search(ctx, db, q)
			return nil, senses, err
		})

	mcp.AddTool(s, &mcp.Tool{Name: "situations", Description: "Find dictionary ideas for a fresh everyday situation. Use the target meaning in a new setting. Neighbors are optional clues, never substitutes or required vocabulary."},
		func(ctx context.Context, _ *mcp.CallToolRequest, q situationQuery) (*mcp.CallToolResult, []suggestion, error) {
			ideas, err := suggestions(ctx, db, q)
			return nil, ideas, err
		})
	return s
}
