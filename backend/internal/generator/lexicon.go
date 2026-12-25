package generator

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Concepts come from the pipeline's read-only artifact, never from model output.
type Sense struct {
	ID       string  `json:"id"`
	Lemma    string  `json:"lemma"`
	Gloss    string  `json:"gloss"`
	Reading  string  `json:"reading,omitempty"`
	Relation string  `json:"relation,omitempty"`
	Score    float64 `json:"score,omitempty"`
}
type Lookup struct {
	Lang      string `json:"lang" jsonschema:"en or ja"`
	Lemma     string `json:"lemma,omitempty" jsonschema:"Exact dictionary form or sense ID"`
	RelatedTo string `json:"relatedTo,omitempty" jsonschema:"Sense ID instead of lemma to list related senses"`
}

func Search(ctx context.Context, db *sql.DB, q Lookup) ([]Sense, error) {
	q.Lemma = strings.TrimSpace(q.Lemma)
	if (q.Lang != "en" && q.Lang != "ja") || (q.Lemma == "") == (q.RelatedTo == "") {
		return nil, errors.New("provide lang (en/ja) and either lemma or relatedTo")
	}
	query := `SELECT id,lemma,gloss,reading,'',0 FROM senses WHERE lang=?1 AND id IN (
        SELECT id FROM senses WHERE lang=?1 AND lemma=?2
        UNION SELECT sense FROM forms WHERE lemma=?2
        UNION SELECT ?2
    ) ORDER BY id LIMIT 50`
	arg := q.Lemma
	if q.RelatedTo != "" {
		query = `SELECT s.id,s.lemma,s.gloss,s.reading,r.kind,r.score
            FROM relations r JOIN senses s ON s.id=r.target
            WHERE s.lang=? AND r.source=? ORDER BY r.score DESC,s.id LIMIT 50`
		arg = q.RelatedTo
	}
	rows, err := db.QueryContext(ctx, query, q.Lang, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Sense{}
	for rows.Next() {
		var s Sense
		if err := rows.Scan(&s.ID, &s.Lemma, &s.Gloss, &s.Reading, &s.Relation, &s.Score); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

var situations = map[string][]string{
	"일상":    {"아침에 늦잠을 잔 뒤", "집안일을 나눌 때"},
	"여행·이동": {"기차를 놓칠 것 같을 때", "숙소에 가는 길을 물을 때"},
	"카페·식당": {"음료를 주문할 때", "예약 시간을 바꿀 때"},
	"친구·관계": {"약속을 미룰 때", "오랜만에 친구를 만날 때"},
	"업무":    {"회의에서 의견을 구할 때", "동료에게 도움을 청할 때"},
	"쇼핑":    {"옷을 교환할 때", "원하는 사이즈를 찾을 때"},
}

func ServeTools(ctx context.Context, db *sql.DB) error {
	return toolServer(db).Run(ctx, &mcp.StdioTransport{})
}

func toolServer(db *sql.DB) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "study", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "lookup", Description: "Look up exact lemmas and related senses in the study dictionary."},
		func(ctx context.Context, _ *mcp.CallToolRequest, q Lookup) (*mcp.CallToolResult, []Sense, error) {
			senses, err := Search(ctx, db, q)
			return nil, senses, err
		})
	mcp.AddTool(s, &mcp.Tool{Name: "situations", Description: "List allowed categories and example everyday situations."},
		func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, map[string][]string, error) {
			return nil, situations, nil
		})
	return s
}
