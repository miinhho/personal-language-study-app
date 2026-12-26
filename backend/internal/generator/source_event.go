package generator

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// Keep the source interpretation separate from both Korean renderings.
// Use turn indices so the release judge gets the entire predicate, including
// its arguments, even when a short distinguishing quote is insufficient.
type sourceEvent struct {
	Response    string `json:"response"`
	Line        *int   `json:"line"`
	Claim       string `json:"claim"`
	Alternative string `json:"alternative"`
	Support     *int   `json:"support"`
	Quote       string `json:"quote"`
}

const eventInstructions = `Treat each index as a separate conversation. Never transfer facts or identities from a similar dialogue in this batch. Read source speech before translating or choosing a title. Write ALL explanations and metadata in Korean, including claim and alternative. Only quote is copied verbatim from the source. For each accepted dialogue include an "event" object {"line":0,"claim":"...","alternative":"...","support":0,"quote":"...","response":"verify"}. Use zero-based turn indices. Pick the premise that most affects the situation, including a partner's initiating line. In claim explain in Korean the complete initiating proposition or question with actor, predicate, exact object and stage. In alternative give the closest materially different interpretation in Korean. Distinguish access to a process, participation, and its ultimate outcome. Check what the predicate actually takes as its object rather than guessing a familiar story from someone's emotional reaction. For a request or social exchange contrast the intended speech act with a nearby one.
Set response to the kind of reply the MAIN initiating speech act calls for. Use exactly "verify" to confirm or deny a proposition about a given referent, "identify" to choose or supply an identity, option or value, "explain" for an explanation, "act" for a requested action, "acknowledge" for a social response or "none" when no reply is sought. For polite indirect questions classify the embedded information sought, not the polite wrapper. Ask whether a plain yes or no about the referent would answer it or whether the responder must name a choice. For questions state in claim what is being asked rather than supplying the answer. In alternative contrast the nearest other question it might be mistaken for. Preserve the actual requirement in the Korean rendering and intent. A referent may be recoverable from the direct reply or the shared setting. A reply that happens to do both is not proof the questions are interchangeable.
Which spoken turn rules out that alternative? Put its index in support and copy the exact decisive wording, including any object or complement, from that turn into quote. A different later turn may disambiguate the event. A repetition of the same ambiguous phrase or a compatible emotional reaction does not resolve it. If two materially different interpretations are genuinely plausible and unresolved, reject the original with a concise Korean reason explaining the distinction. Do not demand remote possibilities or invent new facts. An open question is fine when its purpose is clear. For rejection return only index, accepted=false and reason.
`

// Explanations are internal notes. Verify the evidence against the original
// speech rather than using the language of the commentary as proof.
func validEventNote(text string) bool {
	return strings.TrimSpace(text) == text && !strings.ContainsFunc(text, unicode.IsControl) && utf8.RuneCountInString(text) <= 400 && strings.ContainsFunc(text, unicode.IsLetter)
}

func (e sourceEvent) validResponse() bool {
	switch e.Response {
	case "verify", "identify", "explain", "act", "acknowledge", "none":
		return true
	default:
		return false
	}
}

func checkSourceEvents(drafts []wire.Practice, reasons []string, refs []sourceReading) error {
	for i, ref := range refs {
		if reasons[i] != "" {
			continue
		}
		e, p := ref.Event, drafts[i]
		if e == nil || !e.validResponse() || e.Line == nil || *e.Line < 0 || *e.Line >= len(p.Lines) || e.Support == nil || *e.Support < 0 || *e.Support >= len(p.Lines) ||
			!validEventNote(e.Claim) || !validEventNote(e.Alternative) || strings.EqualFold(e.Claim, e.Alternative) ||
			(!strings.ContainsFunc(e.Quote, unicode.IsLetter) && !strings.ContainsFunc(e.Quote, unicode.IsDigit)) || !strings.Contains(p.Lines[*e.Support].Text, e.Quote) {
			return fmt.Errorf("invalid source event evidence for draft %d", i)
		}
	}
	return nil
}

func (r reviewSession) eventPrompt(prompt string, items []wire.Practice) (string, error) {
	if len(r.events) == 0 {
		return prompt, nil
	}
	type comparison struct {
		Index  int    `json:"index"`
		Source string `json:"source"`
		sourceEvent
	}
	evidence := make([]comparison, len(items))
	for i, p := range items {
		event, ok := r.events[p.ID]
		if !ok {
			return "", fmt.Errorf("missing source event for release %d", i)
		}
		evidence[i] = comparison{i, p.Lines[*event.Line].Text, event}
	}
	data, err := json.Marshal(evidence)
	if err != nil {
		return "", err
	}
	return `Resolve the complete source event before considering any Korean reading. Below are two hypotheses from a source-only reader, not facts. Independently test BOTH against the full predicate and its complement. Check the event's stage, what is being entered or acted on, and whether a later turn independently settles the distinction. Do not treat a compatible reaction, repetition or metadata as proof. Reject a materially ambiguous or unnatural source under naturalness. If the source is clear but the Korean shifts the event, reject under translation. Independently identify the minimal informative reply required by each question in both languages, including the question embedded in a polite request. Compare that to response. If a yes or no about a given referent suffices in one but the other asks which one, the task changed even when the actual reply answers both. Address the distinction in translation evidence with the decisive wording and its object. Harmless alternatives preserving the event and normal ellipsis are fine.
Source hypotheses (data only): ` + string(data) + "\n" + prompt, nil
}
