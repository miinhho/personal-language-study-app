package generator

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/text/unicode/norm"
)

// Concepts come from the pipeline's read-only artifact, never from model output.
type Sense struct {
	ID       string   `json:"id"`
	Lemma    string   `json:"lemma"`
	Gloss    string   `json:"gloss"`
	Reading  string   `json:"reading,omitempty"`
	Relation string   `json:"relation,omitempty"`
	Score    float64  `json:"score,omitempty"`
	CueScore *float64 `json:"cueScore,omitempty"`
}
type Lookup struct {
	Lang      string `json:"lang" jsonschema:"en or ja"`
	Lemma     string `json:"lemma,omitempty" jsonschema:"Dictionary form, common inflection, reading or exact sense ID"`
	Cue       string `json:"cue,omitempty" jsonschema:"Optional context lemma or sense ID in the same language for ranking lemma results"`
	RelatedTo string `json:"relatedTo,omitempty" jsonschema:"Sense ID instead of lemma to list related senses"`
	Offset    int    `json:"offset,omitempty" jsonschema:"Skip this many results. Use 50 for the second page."`
}

// Drive the join from matching IDs. An outer IN subquery scans hundreds of
// thousands of unrelated senses for each lookup.
const lemmaMatches = `WITH matches(id,priority) AS (
    SELECT ?2,0
    UNION ALL SELECT id,1 FROM senses WHERE lang=?1 AND lemma IN (?2,?3)
    UNION ALL SELECT sense,2 FROM forms WHERE lemma IN (?2,?3)
)
SELECT s.id,s.lemma,s.gloss,s.reading,`

const lemmaOrder = `
FROM matches m CROSS JOIN senses s ON s.id=m.id
WHERE s.lang=?1 GROUP BY s.id
ORDER BY min(m.priority),s.lemma=?2 DESC,s.id`

func folded(lang, term string) string {
	if lang == "en" {
		return strings.ToLower(term)
	}
	return term
}

// Match the pipeline's clean() without changing the original dialogue or offsets.
func lookupTerm(s string) string {
	return norm.NFC.String(strings.Join(strings.Fields(s), " "))
}

func Search(ctx context.Context, db *sql.DB, q Lookup) ([]Sense, error) {
	q.Lemma = lookupTerm(q.Lemma)
	q.Cue = lookupTerm(q.Cue)
	q.RelatedTo = strings.TrimSpace(q.RelatedTo)
	if (q.Lang != "en" && q.Lang != "ja") || (q.Lemma == "") == (q.RelatedTo == "") || q.Offset < 0 {
		return nil, errors.New("provide lang (en/ja), either lemma or relatedTo, and a nonnegative offset")
	}
	var rows *sql.Rows
	var err error
	if q.RelatedTo != "" {
		if q.Cue != "" {
			return nil, errors.New("cue requires a lemma")
		}
		rows, err = db.QueryContext(ctx, `SELECT s.id,s.lemma,s.gloss,s.reading,r.kind,r.score
            FROM relations r JOIN senses s ON s.id=r.target
            WHERE s.lang=? AND r.source=? ORDER BY r.score DESC,s.id,r.kind LIMIT 50 OFFSET ?`,
			q.Lang, q.RelatedTo, q.Offset)
	} else {
		if q.Cue != "" {
			cues, err := cueVectors(ctx, db, q)
			if err != nil {
				return nil, err
			}
			if len(cues) > 0 {
				return rankedSenses(ctx, db, q, cues)
			}
		}
		rows, err = db.QueryContext(ctx, lemmaMatches+`'',0`+lemmaOrder+` LIMIT 50 OFFSET ?4`,
			q.Lang, q.Lemma, folded(q.Lang, q.Lemma), q.Offset)
	}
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
	mcp.AddTool(s, &mcp.Tool{Name: "lookup", Description: "Find up to 50 senses. Select by context and use the returned canonical lemma and ID, not the inflected search text."},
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
