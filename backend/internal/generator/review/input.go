package review

import (
	"context"
	"database/sql"

	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
)

// Input is the read-only snapshot available to one daily editor. It does
// not include the learner database, generation history or publication state.
type Input struct {
	Lang  string       `json:"lang"`
	Draft lesson.Draft `json:"draft"`
}

type inputKey struct{}

// WithInput attaches the optional local tool's input to this request only.
func WithInput(ctx context.Context, in Input) context.Context {
	return context.WithValue(ctx, inputKey{}, in)
}

func FromContext(ctx context.Context) (Input, bool) {
	in, ok := ctx.Value(inputKey{}).(Input)
	return in, ok
}

// Check uses the same binding and content checks as publication, with
// disposable coordinates. The publisher still checks the final response.
func (in Input) Check(ctx context.Context, lex *sql.DB, raw string) ([]WordHint, error) {
	if len(raw) > publication.MaxStageBytes {
		return nil, lesson.Invalid("review", "response exceeds %d bytes", publication.MaxStageBytes)
	}
	v, err := Resolve(ctx, lex, in.Lang, in.Draft, raw)
	if err != nil || v.Decision == Reject {
		return nil, err
	}
	draft := in.Draft
	if v.Decision == Correct {
		draft = *v.Draft
	}
	p, err := draft.Practice(ctx, lex, in.Lang, "preview", 1, in.Draft.Category)
	if err != nil {
		return nil, err
	}
	// A card-only edit can uncover words even when the text is unchanged.
	if v.Decision != Correct {
		return nil, nil
	}
	return missingWords(ctx, lex, in.Lang, p.Lines)
}
