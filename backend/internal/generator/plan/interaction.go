package plan

// These are communicative functions, independent of topic, setting, phrasing
// and speaker order. They guide the writer only. See the interaction scales
// in the CEFR Companion Volume (conversation, discussion, collaboration,
// information exchange and transactions).
// Give the writer a reason to talk. Prescribing speech acts in sequence
// encourages speakers to announce an intention even after it is settled.
var functions = [...]string{
	"Two people have a choice to make. A detail one of them knows matters to the decision.",
	"The speakers have different understandings of the same thing.",
	"Something happened to one person that the other would care about.",
	"Something is getting in the way and the other person might be able to help.",
	"An invitation or suggestion puts one person in an awkward position.",
	"One speaker has only part of the story and wants to know more.",
	"One person has news that affects how the other feels.",
	"Both want the same outcome but have different constraints.",
	"Someone is about to act on an assumption the other can check.",
}

// Advance on publication, including across short days. The nine functions
// cycle independently of the eleven categories and who opens the exchange.
func interaction(lang string, position int) string {
	if lang == "ja" {
		position += len(functions) / 2
	}
	return functions[position%len(functions)]
}
