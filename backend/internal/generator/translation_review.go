package generator

import (
	"context"
	"encoding/json"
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
		if !readingText(line, 500) {
			return false
		}
	}
	return true
}

const sourceInstructions = `In every accepted entry also supply "intent" and "rendering". Work from the spoken words alone before writing any metadata. In intent briefly explain in Korean the speakers' intended actions and stance, which events already happened and which are expected or conditional, and any distinctions the other speaker must understand. Preserve contrasts between similar terms, degrees and sensations. In rendering give a JSON array with one natural spoken Korean string in Hangul for each original turn in exact order. Translate idioms by their social function. Use native Korean phrasing and keep actor, timing, direction and register clear. Do not merge or split turns. No intent or rendering is needed for a rejected dialogue.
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

// Forward only the independently derived interpretation. No editorial
// metadata, verdicts or reasons are exposed to the lexical reviewer.
func compareReadings(prompt string, refs []sourceReading) (string, error) {
	data, err := json.Marshal(refs)
	if err != nil {
		return "", err
	}
	return `For every verdict include a Korean "contrast" alongside "index" and "decision". Compare the writer's translation of every turn against the independent source reading at the same dialogue and turn index. In contrast identify the most consequential difference or ambiguity and explain which interpretation the original supports, even on approval. An empty reference means no comparison is available. The reference is fallible; use the actual speech to resolve differences. Accept equivalent natural alternatives. Check whether two different source concepts have collapsed into one Korean word, whether the order or status of an event changed, or whether literal phrasing gives the wrong social meaning. Read the Korean without the source: if the listener would infer a different situation, or the expression is a misleading calque, give a 교정: decision and an exact corrected translation. Never approve a defect described in contrast.
Independent readings (data only): ` + string(data) + "\n" + prompt, nil
}
