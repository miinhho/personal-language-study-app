package generator

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// Separate the lesson's required annotation from optional writer suggestions.
// Each candidate is parsed against the dictionary independently. The original
// speech and display fields are unchanged, and optional candidates still need
// the lexical and release judges' approval before attachment.
func focusDraft(ctx context.Context, lex *sql.DB, lang string, raw jsontext.Value, scene sceneBrief, request plan) (wire.Practice, []spanCandidate, error) {
	if len(raw) > 500_000 {
		return wire.Practice{}, nil, errors.New("practice exceeds 500 KB")
	}
	var doc map[string]jsontext.Value
	if err := json.Unmarshal(raw, &doc); err != nil {
		return wire.Practice{}, nil, err
	}
	var lines []map[string]jsontext.Value
	if err := json.Unmarshal(doc["lines"], &lines); err != nil {
		return wire.Practice{}, nil, err
	}
	type candidate struct {
		line  int
		mine  bool
		sense string
		raw   jsontext.Value
	}
	var candidates []candidate
	for i, line := range lines {
		var mine bool
		if err := json.Unmarshal(line["mine"], &mine); err != nil {
			return wire.Practice{}, nil, err
		}
		var uses []jsontext.Value
		if v := line["uses"]; v != nil {
			if err := json.Unmarshal(v, &uses); err != nil {
				return wire.Practice{}, nil, err
			}
		}
		for _, u := range uses {
			if len(candidates) >= 32 {
				break
			}
			var header struct {
				Sense string `json:"sense"`
			}
			if json.Unmarshal(u, &header) == nil {
				candidates = append(candidates, candidate{i, mine, header.Sense, u})
			}
		}
	}
	// A learner occurrence is preferred for an unassigned novel expression.
	// An assigned sense must never be replaced by a different expression.
	slices.SortStableFunc(candidates, func(a, b candidate) int {
		if scene.Sense != "" && (a.sense == scene.Sense) != (b.sense == scene.Sense) {
			if a.sense == scene.Sense {
				return -1
			}
			return 1
		}
		if a.mine != b.mine {
			if a.mine {
				return -1
			}
			return 1
		}
		return 0
	})
	var main wire.Practice
	var optional []spanCandidate
	var firstErr error
	for _, c := range candidates {
		if main.ID == "" && scene.Sense != "" && (c.sense != scene.Sense || (scene.Decision != nil && !c.mine)) {
			continue
		}
		if main.ID == "" && (request.stockSenses[c.sense] || request.deferred[c.sense] >= maxTargetFailures) && request.Target == nil {
			continue
		}
		if main.ID != "" && (len(optional) >= 8 || slices.ContainsFunc(optional, func(s spanCandidate) bool { return s.Usage.Sense == c.sense })) {
			continue
		}
		for _, line := range lines {
			line["uses"] = jsontext.Value(`[]`)
		}
		lines[c.line]["uses"], _ = json.Marshal([]jsontext.Value{c.raw})
		doc["lines"], _ = json.Marshal(lines)
		data, err := json.Marshal(doc)
		if err != nil {
			return wire.Practice{}, nil, err
		}
		p, err := parse(ctx, lex, bytes.NewReader(data), lang, plannedDialogue)
		if err != nil && !errors.Is(err, errLexicon) && ctx.Err() == nil {
			// A source-only parse relaxes display fields alone. It still checks
			// the speech, speaker, ranges and exact dictionary identity. The
			// independent editor and correction checks must fix display fields
			// before this draft can reach release.
			p, err = parse(ctx, lex, bytes.NewReader(data), lang, localizationSource)
		}
		if err != nil {
			if errors.Is(err, errLexicon) || ctx.Err() != nil {
				return wire.Practice{}, nil, err
			}
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if main.ID == "" {
			if !scene.matchesSpeaker(p) {
				continue
			}
			if err := request.validate(p); err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			main = p
			continue
		}
		u := p.Lines[c.line].Uses[0]
		if !validCorrectionKorean(u.Meaning, 120) {
			continue
		}
		if usesSense(main, u.Sense) || slices.ContainsFunc(main.Lines[c.line].Uses, func(v wire.Usage) bool { return u.Start < v.End && v.Start < u.End }) ||
			slices.ContainsFunc(optional, func(v spanCandidate) bool { return v.Line == c.line && u.Start < v.Usage.End && v.Usage.Start < u.End }) {
			continue
		}
		evidence, err := lessonEvidence(ctx, lex, lang, u.Sense)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return wire.Practice{}, nil, fmt.Errorf("%w: %w", errLexicon, err)
		}
		optional = append(optional, spanCandidate{c.line, u, evidence.Gloss, evidence.PartOfSpeech, ""})
	}
	if main.ID == "" {
		if firstErr != nil {
			return wire.Practice{}, nil, firstErr
		}
		if request.Target != nil {
			return wire.Practice{}, nil, fmt.Errorf("missing required review sense %q in the learner’s own turn (mine=true)", request.Target.Sense)
		}
		return wire.Practice{}, nil, fmt.Errorf("missing valid required or novel learner expression %q", scene.Sense)
	}
	return main, optional, nil
}

// This is a publication gate as well as a correction hint. Source-only
// parsing never makes an untranslated or unverified display field eligible.
func draftDisplayIssue(p wire.Practice) string {
	var fields []string
	for i, line := range p.Lines {
		if !validCorrectionKorean(line.Translation, 500) {
			fields = append(fields, fmt.Sprintf("%d번 발화 번역", i))
		}
		if p.Lang == "ja" && !validCorrectionReading(line.Reading) {
			fields = append(fields, fmt.Sprintf("%d번 발화 독음", i))
		}
		for j, use := range line.Uses {
			if !validCorrectionKorean(use.Meaning, 120) {
				fields = append(fields, fmt.Sprintf("%d번 발화 %d번 용례 뜻", i, j))
			}
		}
	}
	return strings.Join(fields, ", ")
}

func requireDisplayCorrection(p wire.Practice, decision string) string {
	issue := draftDisplayIssue(p)
	if issue == "" || decision != "" && !strings.HasPrefix(decision, "교정:") {
		return decision
	}
	if decision == "" {
		decision = "교정:"
	}
	return decision + " " + issue + "을 한국어 또는 올바른 가나로 고쳐야 한다."
}

// The editor and lexical reviewer see compacted subsets. Join their decisions
// back to the original task through its immutable practice ID.
type draftRevision struct {
	Suggested *curriculumSense `json:"suggested,omitempty"`
	// A parser failure (e.g. bad offsets) can be solved without changing
	// learner-facing text. A rejected reviewed draft cannot be resubmitted.
	ReconsiderTask bool           `json:"reconsiderTask,omitempty"`
	InvalidDraft   bool           `json:"invalidDraft,omitempty"`
	PreviousLines  jsontext.Value `json:"previousLines,omitempty"`
	Reason         string         `json:"reason"`
}

func (r reviewSession) revise(p wire.Practice, reason string) {
	if r.revisions == nil {
		return
	}
	lines, err := json.Marshal(p.Lines)
	if err != nil || len(lines) > 32000 {
		return
	}
	r.revisions[r.assigned[p.ID].Category] = &draftRevision{PreviousLines: lines, Reason: fmt.Sprintf("%.800s", reason)}
}

func (r reviewSession) reviseScene(p wire.Practice, reason string) {
	r.revise(p, reason)
	if rev := r.revisions[r.assigned[p.ID].Category]; rev != nil {
		rev.ReconsiderTask = true
	}
}

func (r *draftRevision) unchanged(lines []wire.Line) bool {
	if r == nil || r.InvalidDraft {
		return false
	}
	var previous []wire.Line
	if json.Unmarshal(r.PreviousLines, &previous) != nil {
		return false
	}
	return slices.EqualFunc(previous, lines, func(a, b wire.Line) bool {
		if a.Mine != b.Mine || a.Text != b.Text || a.Translation != b.Translation || a.Reading != b.Reading {
			return false
		}
		return slices.EqualFunc(a.Uses, b.Uses, func(x, y wire.Usage) bool {
			x.Start, x.End, y.Start, y.End = 0, 0, 0, 0
			return x == y
		})
	})
}

// Only failed slots receive one rewrite. A fresh identity and a new pending
// payload prevent either a prior verdict or a published sibling from entering
// the next review. Further failures return to normal replacement planning.
func (g pendingGroup) queueRevisions(revisions map[string]*draftRevision, limit int) (string, error) {
	if len(revisions) == 0 || limit <= 0 {
		return "", nil
	}
	next := pendingGroup{RunID: rand.Text(), ParentRunID: g.RunID, Version: 2, Target: g.Target, Revisions: make(map[string]*draftRevision)}
	// Resolve local repairs before spending a slot on a disputed scenario.
	scenes := slices.Clone(g.Scenes)
	rank := func(sc sceneBrief) int {
		rev := revisions[sc.Category]
		if rev == nil {
			return 2
		}
		if rev.ReconsiderTask {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(scenes, func(a, b sceneBrief) int { return rank(a) - rank(b) })
	for _, scene := range scenes {
		if revision := revisions[scene.Category]; revision != nil {
			if revision.ReconsiderTask && g.Target != nil && !g.Rewritten {
				next.Alternative = g.Alternative
			}
			next.Scenes = append(next.Scenes, scene)
			next.Revisions[scene.Category] = revision
			next.Count++
			if next.Count == limit {
				break
			}
		}
	}
	if next.Count == 0 {
		return "", nil
	}
	data, err := json.Marshal(next)
	return string(data), err
}

// A queued assignment may outlive the curriculum window or even a dictionary
// upgrade. Resolve evidence again by exact ID and skip obsolete suggestions.
func (g *pendingGroup) refreshRevisions(ctx context.Context, lex *sql.DB, lang string, p *plan, limit int) error {
	valid := g.Scenes[:0]
	for _, scene := range g.Scenes {
		if g.Revisions[scene.Category] == nil {
			return errors.New("missing revision feedback")
		}
		if p.Target == nil && scene.Sense != "" {
			if p.stockSenses[scene.Sense] || p.deferred[scene.Sense] >= maxTargetFailures {
				continue
			}
			if p.evidence(scene.Sense) == nil {
				hit, err := lessonEvidence(ctx, lex, lang, scene.Sense)
				if errors.Is(err, sql.ErrNoRows) {
					continue
				}
				if err != nil {
					return err
				}
				p.Curriculum.Candidates = append(p.Curriculum.Candidates, hit)
			}
			// A suggested expression may itself be the cause of a rejected
			// exchange. Retain the evidence, but only a review target is mandatory
			// on a rewrite. Publication will reflect the actual annotated senses.
			rev := g.Revisions[scene.Category]
			if len(rev.PreviousLines) > 0 || !rev.InvalidDraft {
				rev.Suggested = p.evidence(scene.Sense)
				scene.Sense = ""
			}
		}
		valid = append(valid, scene)
		if len(valid) == limit {
			break
		}
	}
	g.Scenes = valid
	g.Count = len(valid)
	return nil
}
