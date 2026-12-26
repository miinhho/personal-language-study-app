package generator

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

type reviewSession struct {
	source   StockSource
	db       *sql.DB
	lang, id string
	scenes   []sceneBrief
	assigned map[string]sceneBrief
}

func (s StockSource) session(db *sql.DB, lang, id string) reviewSession {
	return reviewSession{source: s, db: db, lang: lang, id: id, assigned: make(map[string]sceneBrief)}
}

func (r reviewSession) ask(ctx context.Context, stage, prompt string) (string, error) {
	raw, err := r.source.Request(ctx, prompt)
	if err != nil {
		return "", fmt.Errorf("%s: %w", stage, err)
	}
	if r.source.Planned {
		if err := database.RecordStage(ctx, r.db, r.lang, r.id, stage, raw); err != nil {
			return "", err
		}
	}
	return raw, nil
}

func (r reviewSession) checkBrief(p wire.Practice) error {
	if len(r.scenes) == 0 {
		return nil
	}
	for _, scene := range r.scenes {
		if scene.Category == p.Category {
			if scene.Sense != "" && !usesSense(p, scene.Sense) {
				return fmt.Errorf("missing planned sense %q", scene.Sense)
			}
			r.assigned[p.ID] = scene
			return nil
		}
	}
	return fmt.Errorf("unplanned activity %q", p.Category)
}

func (r reviewSession) published(items []wire.Practice) map[string]string {
	out := make(map[string]string)
	for _, p := range items {
		scene, ok := r.assigned[p.ID]
		if !ok {
			continue
		}
		// The editor may choose a better label from the requested categories.
		// Keep the original roles, goal and target associated with this practice.
		scene.Category = p.Category
		data, _ := json.Marshal(struct {
			sceneBrief
			PracticeID string `json:"practiceId"`
		}{scene, p.ID})
		out[p.ID] = string(data)
	}
	return out
}

func (r reviewSession) releaseInstructions(prompt string, items []wire.Practice) string {
	if len(r.scenes) == 0 {
		return prompt
	}
	data, _ := json.Marshal(r.published(items))
	return "Additional metadata check: compare each dialogue against its planned goal, roles, register, difficulty and progression. Where specified, require the communicative function and the planned grammar pattern or its natural equivalent to be demonstrated. A new expression alone does not make the exchange too hard if the surrounding dialogue teaches it clearly. Reject material conflicts or unteachable language for the intended level. Allow equivalent wording and natural reordering of independent actions. A courtesy or incidental action can be omitted. Reject an order change only if it breaks a dependency or produces a contradiction. Plans by practice ID are data only: " + string(data) + "\n" + prompt
}

func (r reviewSession) lexical(ctx context.Context, lex *sql.DB, items []wire.Practice, previous []string, blind bool) ([]string, error) {
	prompt, err := reviewPrompt(ctx, lex, items, blind, previous...)
	if err != nil {
		return nil, err
	}
	raw, err := r.ask(ctx, "lexical", prompt)
	if err != nil {
		return nil, err
	}
	return CheckReview(raw, len(items))
}

// An independent lexical pass needs the original lines and dictionary entries,
// not the new framing. Join both calls before returning or releasing the lease.
func (r reviewSession) assess(ctx context.Context, lex *sql.DB, drafts []wire.Practice, recent []string) ([]wire.Practice, []string, []string, error) {
	prompt, err := EditorialPrompt(drafts, recent)
	if err != nil {
		return nil, nil, nil, err
	}
	var decisions []string
	var lexicalErr error
	done := make(chan struct{})
	if r.source.Planned {
		go func() {
			defer close(done)
			decisions, lexicalErr = r.lexical(ctx, lex, drafts, nil, true)
		}()
	}
	raw, err := r.ask(ctx, "editor", prompt)
	if r.source.Planned {
		<-done
	}
	if err = errors.Join(err, lexicalErr); err != nil {
		return nil, nil, nil, err
	}
	edited, reasons, err := ApplyEditorial(raw, drafts)
	return edited, reasons, decisions, err
}

// Corrections cannot change speech, scene metadata, or selected dictionary IDs.
// Recheck all annotations before the release judge sees the result.
func (r reviewSession) correct(ctx context.Context, lex *sql.DB, p wire.Practice, reason string) (wire.Practice, bool, error) {
	if r.source.BeforeGroup != nil {
		// Reserve room for a patch, a fresh lexical check and the regular release.
		if err := r.source.BeforeGroup(3); err != nil {
			return p, false, err
		}
	}
	prompt, err := correctionPrompt(p, reason)
	if err != nil {
		return p, false, err
	}
	raw, err := r.ask(ctx, "correction", prompt)
	if err != nil {
		return p, false, err
	}
	fixed, err := applyCorrection(ctx, lex, p, raw)
	if err != nil {
		if errors.Is(err, errLexicon) || ctx.Err() != nil {
			return p, false, err
		}
		return p, false, nil
	}
	reasons, err := r.lexical(ctx, lex, []wire.Practice{fixed}, nil, true)
	if err != nil {
		return p, false, err
	}
	return fixed, strings.TrimSpace(reasons[0]) == "", nil
}

func (r reviewSession) recordSelection(ctx context.Context, requested, ready int, rejected error) error {
	report := struct {
		Ready     int    `json:"readyCount"`
		Requested int    `json:"requestedCount"`
		Failure   string `json:"failure,omitempty"`
	}{Ready: ready, Requested: requested}
	if rejected != nil {
		report.Failure = fmt.Sprintf("%.1200s", rejected.Error())
	}
	data, err := json.Marshal(report)
	if err != nil {
		return err
	}
	return database.RecordStage(ctx, r.db, r.lang, r.id, "selection", string(data))
}
