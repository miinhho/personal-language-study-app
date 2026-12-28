package author

import (
	"github.com/miinhho/personal-language-study-app/backend/internal/generator/plan"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
)

const producerInstructions = `Produce one short dialogue a Korean learner can listen to and act out. Start with an everyday goal, not a vocabulary list. Make the main activity fit assignment.category as the most specific choice in the catalog. Reserve general daily life for activities with no closer fit. Keep the exchange approachable. Choose words that fit the speakers, their relationship and what they need to say. When replacing a rejected scene, use feedback to avoid its premise.

Use assignment.interaction as background motivation, never as lines to perform. Decide what each speaker needs from the other. Let each reply follow from what the speaker actually learned. If a choice depends on a fact neither knows yet, let them check it or keep the choice conditional. Once something is settled, move on or end the exchange. A brief acknowledgment can be enough. Read the conversation aloud as two people: cut any sentence that merely restates the previous speaker's point for practice. Keep repetition that actually confirms, repairs or conveys emotion. Check who knows what, who acts and whether the final actions still make sense given the original need.

Read recentOpenings newest first, including learnerTurns. Vary the social action, premise and wording across recentSituations and categorySituations. Choose who opens and who helps from the scene; follow preferredOpener when it fits.`

// Write exposes recent experience and the next planned activity to the writer.
func Write(lang string, a plan.Assignment, feedback string) (string, error) {
	opener := ""
	// Nudge a streak without forcing every other exchange to start alike.
	if h := a.RecentOpenings; len(h) >= 2 && h[0].Mine == h[1].Mine {
		opener = "learner"
		if h[0].Mine {
			opener = "partner"
		}
	}
	return request{PreferredOpener: opener, Catalog: lesson.Categories(), Lang: lang, Assignment: a, Feedback: feedback}.render(producerInstructions)
}
