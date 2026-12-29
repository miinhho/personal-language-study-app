package studytools

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"

	"github.com/miinhho/personal-language-study-app/backend/internal/generator/review"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/lexicon"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func ServeTools(ctx context.Context, db *sql.DB, input *review.Input) error {
	return server(db, input).Run(ctx, &mcp.StdioTransport{})
}

func Server(db *sql.DB) *mcp.Server {
	return server(db, nil)
}

type reviewRequest struct {
	Verdict string `json:"verdict" jsonschema:"The complete proposed final verdict encoded as a JSON string"`
}

type reviewResult struct {
	Valid   bool              `json:"valid"`
	Problem string            `json:"problem,omitempty"`
	Missing []review.WordHint `json:"missingWords,omitempty"`
}

func server(db *sql.DB, input *review.Input) *mcp.Server {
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
	if input != nil {
		mcp.AddTool(s, &mcp.Tool{
			Name: "check_review", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
			Description: "Check the exact final review JSON against the original draft and dictionary without publishing. Correct any reported problem before submitting.",
		}, func(ctx context.Context, _ *mcp.CallToolRequest, q reviewRequest) (*mcp.CallToolResult, reviewResult, error) {
			hints, err := input.Check(ctx, db, q.Verdict)
			slog.Info("check_review", "valid", err == nil)
			result := reviewResult{Valid: err == nil, Missing: hints}
			if err != nil {
				var defect *lesson.Defect
				if errors.As(err, &defect) {
					result.Problem = err.Error()
				} else {
					result.Problem = "Review validation is unavailable. Submit the proposed verdict for final verification."
				}
			}
			return nil, result, nil
		})
	}
	return s
}
