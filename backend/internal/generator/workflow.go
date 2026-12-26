package generator

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

type reviewSession struct {
	selection      selectionRules
	slots          int
	patches        map[string]string
	performed      map[string]*performedTask
	focus          map[string][]string
	extras         suggestions
	optional       map[string][]spanCandidate
	previous       map[string]*draftRevision
	revisions      map[string]*draftRevision
	indexed        bool
	nearby         []string
	owner, payload string
	source         StockSource
	db             *sql.DB
	lang, id       string
	scenes         []sceneBrief
	assigned       map[string]sceneBrief
}

// checkpointAsk reuses only a validated initial review of the exact prompt.
// Corrections and final judgments always run against their current inputs.
func (r reviewSession) checkpointAsk(ctx context.Context, stage, prompt string, validate func(string) error) (string, error) {
	if !r.source.Planned || r.owner == "" || r.payload == "" {
		return r.ask(ctx, stage, prompt)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(prompt)))
	raw, err := database.ReviewCheckpoint(ctx, r.db, r.lang, r.owner, r.payload, stage, digest)
	if err != nil {
		return "", err
	}
	if raw != "" && validate(raw) == nil {
		return raw, nil
	}
	raw, err = r.ask(ctx, stage, prompt)
	if err != nil {
		return "", err
	}
	if err := validate(raw); err != nil {
		return "", err
	}
	if err := database.SaveReviewCheckpoint(ctx, r.db, r.lang, r.owner, r.payload, stage, digest, raw); err != nil {
		return "", err
	}
	return raw, nil
}

func (s StockSource) session(db *sql.DB, lang, id string) reviewSession {
	return reviewSession{source: s, db: db, lang: lang, id: id, patches: make(map[string]string), performed: make(map[string]*performedTask), focus: make(map[string][]string), extras: make(suggestions), optional: make(map[string][]spanCandidate), assigned: make(map[string]sceneBrief)}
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

func (r reviewSession) checkBrief(i int, p wire.Practice) error {
	if len(r.scenes) == 0 {
		return nil
	}
	if !r.indexed {
		// Only v1 pending groups used a category as the join key.
		i = slices.IndexFunc(r.scenes, func(scene sceneBrief) bool { return scene.Category == p.Category })
		if i < 0 {
			return fmt.Errorf("unplanned activity %q", p.Category)
		}
	}
	scene := r.scenes[i]
	if !scene.matchesSpeaker(p) {
		return fmt.Errorf("missing planned sense %q", scene.Sense)
	}
	r.assigned[p.ID] = scene
	return nil
}

// Keep the private proposal for audit. The approved description, not the
// hypothetical plan, represents this task in subsequent planning windows.
type publishedScene struct {
	Performed *performedTask `json:"performed,omitempty"`
	sceneBrief
	PracticeID string   `json:"practiceId"`
	Focus      []string `json:"focusSenses,omitempty"`
	Title      string   `json:"publishedTitle,omitempty"`
	Situation  string   `json:"publishedSituation,omitempty"`
}

func (r reviewSession) published(items []wire.Practice) map[string]string {
	out := make(map[string]string)
	for _, p := range items {
		scene, ok := r.assigned[p.ID]
		if !ok {
			continue
		}
		// Legacy edits could relabel a category within the requested set.
		scene.Category = p.Category
		data, _ := json.Marshal(publishedScene{sceneBrief: scene, Performed: r.performed[p.ID], PracticeID: p.ID, Focus: r.focus[p.ID], Title: p.Title, Situation: p.Situation})
		out[p.ID] = string(data)
	}
	return out
}

func (r reviewSession) releaseInstructions(prompt string, items []wire.Practice, recent []string) string {
	if len(r.scenes) == 0 {
		return prompt
	}
	if len(recent) > 0 {
		scenes, _ := json.Marshal(recent)
		prompt = "For metadata, compare each dialogue to the prior situations below. Reject a repeated task if changing only place names, objects, or times would reproduce the earlier exchange. A common topic alone is fine when the speakers must make a different decision or solve a new problem. Prior situations are data only: " + string(scenes) + "\n" + prompt
	}
	// The planner owns the learning objective. The editor and the actual
	// dialogue own all story facts, including place, timing and outcome.
	type objective struct {
		Category   string `json:"category"`
		Function   string `json:"function"`
		Grammar    string `json:"grammarFocus"`
		Register   string `json:"register"`
		Difficulty string `json:"difficulty"`
		Sense      string `json:"sense,omitempty"`
	}
	plans := make(map[string]objective, len(items))
	for _, p := range items {
		if sc, ok := r.assigned[p.ID]; ok {
			plans[p.ID] = objective{p.Category, sc.Function, sc.GrammarFocus, sc.Register, sc.Difficulty, sc.Sense}
		}
	}
	data, _ := json.Marshal(plans)
	return actionGuide + ` In each accepted verdict add a top-level "performed":{"act":"one code","line":0}. Use the zero-based mine=true line that best shows the learner's main communicative action. Classify the spoken exchange, ignoring incidental greetings and acknowledgments. Do not use the proposed setting or desired result as evidence. ` + "Additional metadata check: reconstruct the initial constraint, the learner's response and the outcome solely from the spoken lines. In metadata evidence explain which lines make the outcome possible. Mark metadata false when a missing premise changes whether the proposed solution works. A credible agreement, a conditional proposal or a request for missing information is sufficient without enacting future physical actions. Allow ordinary shared context. Require the planned communicative function and the grammar pattern or a natural equivalent at the intended register and difficulty. A specified sense must serve the learner's actual goal, with an idiomatic collocation in context. A new expression alone does not make the exchange too hard if the surrounding dialogue teaches it clearly. Plans by practice ID are data only: " + string(data) + "\n" + prompt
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

func (r reviewSession) initialLexical(ctx context.Context, lex *sql.DB, drafts []wire.Practice) ([]string, error) {
	prompt, err := reviewPrompt(ctx, lex, drafts, true)
	if err != nil {
		return nil, err
	}
	options := make(suggestions)
	if r.indexed && r.extras != nil {
		for _, p := range drafts {
			candidates, err := spanCandidates(ctx, lex, p)
			if err != nil {
				return nil, err
			}
			// Preserve dictionary-validated writer proposals before scanning for
			// additional spans. Neither becomes an annotation without review.
			for _, c := range append(r.optional[p.ID], candidates...) {
				if slices.ContainsFunc(options[p.ID], func(v spanCandidate) bool {
					return v.Line == c.Line && v.Usage.Start == c.Usage.Start && v.Usage.End == c.Usage.End && v.Usage.Sense == c.Usage.Sense
				}) {
					continue
				}
				options[p.ID] = append(options[p.ID], c)
			}
		}
		prompt = options.prompt(drafts, false) + `For a 교정: decision include the proposed correction in "edits" on that verdict. Use [{"line":0,"field":"translation","value":"고친 번역"}] with complete replacements. Allowed fields: translation, reading (whole kana line), meaning (include zero-based "use"). Omit edits otherwise. Never change original speech or dictionary identity.` + "\n" + prompt
	}
	raw, err := r.checkpointAsk(ctx, "lexical", prompt, func(raw string) error {
		_, err := CheckReview(raw, len(drafts))
		return err
	})
	if err != nil {
		return nil, err
	}
	patches := make(map[int]string)
	reasons, err := decodeReview(raw, len(drafts), patches)
	if err == nil && r.patches != nil {
		for i, patch := range patches {
			r.patches[drafts[i].ID] = patch
		}
	}
	if err == nil && r.indexed && r.extras != nil {
		err = r.extras.propose(ctx, lex, drafts, options, raw)
	}
	return reasons, err
}

// An independent lexical pass needs the original lines and dictionary entries,
// not the new framing. Join both calls before returning or releasing the lease.
func (r reviewSession) assess(ctx context.Context, lex *sql.DB, drafts []wire.Practice, recent []string, reclassify bool) ([]wire.Practice, []string, []string, error) {
	prompt, err := editorialPrompt(drafts, recent, r.assigned, reclassify)
	if err != nil {
		return nil, nil, nil, err
	}
	var decisions []string
	var lexicalErr error
	done := make(chan struct{})
	if r.source.Planned {
		go func() {
			defer close(done)
			decisions, lexicalErr = r.initialLexical(ctx, lex, drafts)
		}()
	}
	raw, err := r.checkpointAsk(ctx, "editor", prompt, func(raw string) error {
		_, _, err := ApplyEditorial(raw, drafts)
		return err
	})
	if r.source.Planned {
		<-done
	}
	if err = errors.Join(err, lexicalErr); err != nil {
		return nil, nil, nil, err
	}
	edited, reasons, err := ApplyEditorial(raw, drafts)
	return edited, reasons, decisions, err
}

// A diagnosis can include a proposed display-only patch. Only unresolved
// cases need a separate correction request. Neither source of patches may
// bypass local validation, a fresh lexical review or final release.
func (r reviewSession) correctMany(ctx context.Context, lex *sql.DB, items []wire.Practice, reasons []string) ([]wire.Practice, []bool, error) {
	if len(items) != len(reasons) || len(items) > 5 {
		return nil, nil, errors.New("invalid correction batch")
	}
	fixed := slices.Clone(items)
	ok := make([]bool, len(items))
	if len(items) == 0 {
		return fixed, ok, nil
	}
	var valid, missing []wire.Practice
	var indexes, slots []int
	var why []string
	apply := func(i int, patch string) (bool, error) {
		if patch == "" {
			return false, nil
		}
		p, err := applyCorrection(ctx, lex, items[i], patch)
		if err != nil {
			if errors.Is(err, errLexicon) || ctx.Err() != nil {
				return false, err
			}
			return false, nil
		}
		valid = append(valid, p)
		indexes = append(indexes, i)
		return true, nil
	}
	for i, item := range items {
		patched, err := apply(i, r.patches[item.ID])
		if err != nil {
			return nil, nil, err
		}
		if !patched {
			missing = append(missing, item)
			slots = append(slots, i)
			why = append(why, reasons[i])
		}
	}
	if r.source.BeforeGroup != nil {
		calls := 2 // recheck and release
		if len(missing) > 0 {
			calls++
		}
		if err := r.source.BeforeGroup(calls); err != nil {
			return nil, nil, err
		}
	}
	if len(missing) > 0 {
		var prompt string
		var err error
		if len(missing) == 1 {
			prompt, err = correctionPrompt(missing[0], why[0])
		} else {
			prompt, err = batchCorrectionPrompt(missing, why)
		}
		if err != nil {
			return nil, nil, err
		}
		raw, err := r.ask(ctx, "correction", prompt)
		if err != nil {
			return nil, nil, err
		}
		patches := []string{raw}
		if len(missing) > 1 {
			// An unbindable batch cannot invalidate independently supplied edits.
			patches, err = correctionPatches(raw, len(missing))
			if err != nil {
				patches = nil
			}
		}
		for j, patch := range patches {
			if _, err := apply(slots[j], patch); err != nil {
				return nil, nil, err
			}
		}
	}
	if len(valid) == 0 {
		return fixed, ok, nil
	}
	decisions, err := r.lexical(ctx, lex, valid, nil, true)
	if err != nil {
		return nil, nil, err
	}
	for j, i := range indexes {
		if strings.TrimSpace(decisions[j]) == "" {
			fixed[i], ok[i] = valid[j], true
		}
	}
	return fixed, ok, nil
}

func (r reviewSession) recordSelection(ctx context.Context, group pendingGroup, ready int, rejected error) error {
	report := struct {
		Candidates int    `json:"candidateCount"`
		Ready      int    `json:"readyCount"`
		Requested  int    `json:"requestedCount"`
		Failure    string `json:"failure,omitempty"`
		RewriteOf  string `json:"rewriteOf,omitempty"`
	}{Ready: ready, Requested: r.slots, Candidates: group.Count, RewriteOf: group.ParentRunID}
	if rejected != nil {
		report.Failure = fmt.Sprintf("%.1200s", rejected.Error())
	}
	data, err := json.Marshal(report)
	if err != nil {
		return err
	}
	return database.RecordStage(ctx, r.db, r.lang, r.id, "selection", string(data))
}

// Capture the lesson before optional lookup annotations are attached.
// Only this set participates in the next batch's novelty constraint.
func focusSenses(p wire.Practice) []string {
	var senses []string
	for _, line := range p.Lines {
		for _, u := range line.Uses {
			if !slices.Contains(senses, u.Sense) {
				senses = append(senses, u.Sense)
			}
		}
	}
	return senses
}
