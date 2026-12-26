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
	Rendering []string `json:"rendering,omitempty"`
	Intent    string   `json:"intent,omitempty"`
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
		prompt = sourceInstructions + prompt
		refs = make([]sourceReading, len(drafts))
	}
	var edited []wire.Practice
	var reasons []string
	decode := func(raw string) error {
		var err error
		clear(refs)
		edited, reasons, err = readEditorial(raw, drafts, refs)
		return err
	}
	raw, err := r.checkpointAsk(ctx, "editor", prompt, decode)
	if err == nil && edited == nil {
		err = decode(raw)
	}
	return edited, reasons, refs, err
}

// The editor translates without the writer's help. Adopt a complete rendition
// as one unit so adjacent replies keep their intended register and polarity.
// Preserve the writer's alternative only as evidence for the lexical judge.
func adoptReading(p *wire.Practice, src sourceReading) sourceReading {
	lines := slices.Clone(p.Lines)
	alternate := sourceReading{Intent: src.Intent, Rendering: make([]string, len(lines))}
	for i := range lines {
		alternate.Rendering[i] = lines[i].Translation
		lines[i].Translation = src.Rendering[i]
		lines[i].Uses = slices.Clone(lines[i].Uses)
	}
	p.Lines = lines
	return alternate
}

type turnComparisonEvidence struct {
	Quote     string `json:"quote"`
	Inference string `json:"inference"`
	Match     bool   `json:"match"`
}

func supportsApproval(turns []turnComparisonEvidence, senses []string, p wire.Practice) bool {
	if len(turns) != len(p.Lines) {
		return false
	}
	n := 0
	for i, line := range p.Lines {
		check := turns[i]
		if !check.Match || !readingText(check.Quote, 500) || !strings.Contains(line.Translation, check.Quote) || !readingText(check.Inference, 500) {
			return false
		}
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

const turnComparison = `Independent readings contain a source editor's intent and the original writer's alternative rendering, both fallible. The translation in each draft line is the actual candidate. Work in this order for EACH turn:
1. Copy the critical clause verbatim from the candidate translation into quote, including the Korean ending or connective. Do not substitute the alternative rendering. Give a short standalone Korean inference from those exact words as heard in the Korean conversation. Do not silently fix the candidate's grammar, supply a future intention, or import a missing distinction from the original. Consider who performs the next action, whether a reason concerns a past event or a future plan, and what a native listener would take literally.
2. Only then compare that inference to original speech and independentReadings at the same dialogue and turn. Distinguish an actual state or completed action from a property or capability. Do not invent a way of moving, holding or acting. Check adjacent turns for collapsed distinctions between different concepts, degrees or sensations. Mark match false and correct a materially misleading calque or missing distinction. Preserve idiomatic alternatives and recoverable implications, including natural causal links. Do not rewrite for style or merely to mirror a reference. An empty reference leaves the original authoritative.
3. Separately in senses give one short Korean explanation per use in line and use order identifying the contextual sense and why its dictionary definition fits or fails. Even a perfect translation cannot justify an incorrect sense.
Return only a JSON array of objects shaped {"index":0,"turns":[{"quote":"원문 그대로의 번역 구절","inference":"청자가 이해하는 뜻","match":true}],"senses":["문맥에서 쓰인 뜻과 사전 정의의 관계"],"decision":"ok"}. For approval require exactly one turns entry per line in order, all match true, and one senses entry per use ([] for none). Return the array`
