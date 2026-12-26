package generator

import (
	"context"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

type sourceReading struct {
	Event     *sourceEvent `json:"event,omitempty"`
	Rendering []string     `json:"rendering,omitempty"`
	Intent    string       `json:"intent,omitempty"`
}

func readingText(s string, max int) bool {
	return utf8.RuneCountInString(s) <= max && contains(s, unicode.Hangul) && !strings.ContainsFunc(s, unicode.IsControl)
}

func (r sourceReading) valid(count int) bool {
	if len(r.Rendering) != count || !readingText(r.Intent, 500) {
		return false
	}
	for _, line := range r.Rendering {
		if !validCorrectionKorean(line, 500) {
			return false
		}
	}
	return true
}

const sourceInstructions = `In every accepted entry also supply "intent" and "rendering". Work from the spoken words alone before writing any metadata. In intent briefly explain in Korean the speakers' intended actions and stance, which events already happened and which are expected or conditional, and any distinctions the other speaker must understand. Distinguish actual resulting states from potential abilities or general properties. Preserve contrasts between similar terms, degrees and sensations. In rendering give a JSON array with one natural spoken Korean string in Hangul for each original turn in exact order. Translate idioms by their social function. Use native Korean phrasing and keep actor, timing, direction and register clear. Do not merge or split turns. No intent or rendering is needed for a rejected dialogue.
`

func (r reviewSession) readSource(ctx context.Context, drafts []wire.Practice, recent []string, reclassify bool) ([]wire.Practice, []string, []sourceReading, error) {
	prompt, err := editorialPrompt(drafts, recent, r.assigned, reclassify)
	if err != nil {
		return nil, nil, nil, err
	}
	var refs []sourceReading
	if r.indexed {
		prompt = eventInstructions + sourceInstructions + prompt
		refs = make([]sourceReading, len(drafts))
	}
	var edited []wire.Practice
	var reasons []string
	decode := func(raw string) error {
		var err error
		clear(refs)
		edited, reasons, err = readEditorial(raw, drafts, refs)
		if err != nil {
			return err
		}
		return checkSourceEvents(drafts, reasons, refs)
	}
	raw, err := r.checkpointAsk(ctx, "editor", prompt, decode)
	if err == nil && edited == nil {
		err = decode(raw)
	}
	if err == nil && r.events != nil {
		for i, ref := range refs {
			if reasons[i] == "" {
				r.events[drafts[i].ID] = *ref.Event
			}
		}
	}
	return edited, reasons, refs, err
}

// The editor translates without the writer's help. Adopt a complete rendition
// as one unit so adjacent replies keep their intended register and polarity.
// Preserve the writer's alternative only as evidence for the lexical judge.
func adoptReading(p *wire.Practice, src sourceReading) sourceReading {
	lines := slices.Clone(p.Lines)
	alternate := sourceReading{Event: src.Event, Intent: src.Intent, Rendering: make([]string, len(lines))}
	for i := range lines {
		if validCorrectionKorean(lines[i].Translation, 500) {
			alternate.Rendering[i] = lines[i].Translation
		}
		lines[i].Translation = src.Rendering[i]
		lines[i].Uses = slices.Clone(lines[i].Uses)
	}
	p.Lines = lines
	return alternate
}

type turnComparisonEvidence struct {
	Line      *int   `json:"line,omitempty"`
	Quote     string `json:"quote"`
	Inference string `json:"inference"`
	Match     bool   `json:"match"`
}

// A reviewer may split a multi-sentence turn. Accept extra fragments only
// when they map uniquely to one turn, in order, without gaps or overlaps.
func alignedQuotes(turns []turnComparisonEvidence, lines []wire.Line) bool {
	if len(turns) < len(lines) || len(lines) == 0 {
		return false
	}
	current, end := -1, 0
	indexed := turns[0].Line != nil
	for i, check := range turns {
		if !check.Match || !readingText(check.Quote, 500) || !readingText(check.Inference, 500) || (check.Line != nil) != indexed {
			return false
		}
		target := i
		split := len(turns) > len(lines)
		if indexed {
			target = *check.Line
		} else if split {
			target = -1
			for j, line := range lines {
				if strings.Contains(line.Translation, check.Quote) {
					if target >= 0 {
						return false
					}
					target = j
				}
			}
		}
		if target < 0 || target >= len(lines) || target < current || target > current+1 {
			return false
		}
		text := lines[target].Translation
		start := strings.Index(text, check.Quote)
		if start < 0 || split && start != strings.LastIndex(text, check.Quote) {
			return false
		}
		if target == current {
			if start < end || strings.TrimSpace(text[end:start]) != "" {
				return false
			}
		}
		current, end = target, start+len(check.Quote)
	}
	return current == len(lines)-1
}

func supportsApproval(turns []turnComparisonEvidence, senses []string, p wire.Practice) bool {
	if !alignedQuotes(turns, p.Lines) {
		return false
	}
	n := 0
	for _, line := range p.Lines {
		n += len(line.Uses)
	}
	if len(senses) != n {
		return false
	}
	for _, reason := range senses {
		if !readingText(reason, 500) {
			return false
		}
	}
	return true
}

const koreanExchange = "Read the Korean conversation alone. For every question and reply, identify what the question asks, whether it is positive or negative and which proposition a Korean listener understands the reply to affirm or deny. Check that the response particle and the rest of the answer agree with each other and with the original exchange. Evaluate how the adjacent turns work together after any change. Reject contradictory replies even when both lines look plausible separately. "

const turnComparison = `Independent readings are fallible. The source editor supplies intent and translation. Judge ONLY translation. alternativeOnly is the writer's suggestion for cross-checking, never the text to quote or approve. Work in this order for EACH turn:
1. Each line is one whole speaker turn, even if several sentences. For each line number once, copy its number into line and an exact contiguous critical clause of its translation into quote including its Korean ending. Never split a turn. Give a short standalone Korean inference from those exact words as heard in the Korean conversation. Do not silently fix the candidate's grammar, supply a future intention, or import a missing distinction from the original. Consider who performs the next action, whether a reason concerns a past event or a future plan, and what a native listener would take literally.
2. Only then compare that inference to original speech, intent and alternativeOnly for this line. For each modifier verify entailment in both directions. Does the Korean require a specific state or completed action if the original requires it, or allow a mere property or ability? Preserve material qualifiers in inference. Do not invent a way of moving, holding or acting. Check adjacent turns for collapsed distinctions between different concepts, degrees or sensations. Mark match false and correct a materially misleading calque or missing distinction. Preserve idiomatic alternatives and recoverable implications, including natural causal links. Do not rewrite for style or merely to mirror a reference. An empty reference leaves the original authoritative.
3. Separately in senses give one short Korean explanation per use in line and use order identifying the contextual sense and why its dictionary definition fits or fails. Even a perfect translation cannot justify an incorrect sense.
Return only a JSON array of objects shaped {"index":0,"turns":[{"line":0,"quote":"translation에서 그대로 인용한 구절","inference":"청자가 이해하는 뜻","match":true}],"senses":["문맥에서 쓰인 뜻과 사전 정의의 관계"],"decision":"ok"}. For approval require exactly one turns entry per line in order, all match true, and exactly senseCount entries in senses, one per use ([] for none). Return the array`
