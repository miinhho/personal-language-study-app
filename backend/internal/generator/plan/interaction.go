package plan

// These are communicative functions, independent of topic, setting, phrasing
// and speaker order. They guide the writer only. See the interaction scales
// in the CEFR Companion Volume (conversation, discussion, collaboration,
// information exchange and transactions).
var functions = [...]string{
	"Compare options and explain a preference",
	"Clear up a misunderstanding",
	"Relate an experience and respond to the other person's reaction",
	"Offer a practical solution and explain how it works",
	"Turn down a suggestion tactfully and offer an alternative",
	"Find out what happened by asking a follow-up question",
	"React to news and express a feeling",
	"Negotiate a compromise between different constraints",
	"Check an assumption and explain the consequences",
}

// Advance on publication, including across short days. The nine functions
// cycle independently of the eleven categories and alternating opening turn.
func interaction(lang string, position int) string {
	if lang == "ja" {
		position += len(functions) / 2
	}
	return functions[position%len(functions)]
}
