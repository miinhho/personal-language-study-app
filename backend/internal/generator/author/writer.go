package author

import (
	"github.com/miinhho/personal-language-study-app/backend/internal/generator/plan"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
)

const producerInstructions = `Produce one short dialogue a Korean learner can listen to and act out. Start with an everyday goal, not a vocabulary list. Make the main activity fit assignment.category as the most specific choice in the catalog. Reserve general daily life for activities with no closer fit. Use learner history to judge difficulty. Keep a new learner's exchange approachable. When replacing a rejected scene, use feedback to avoid its premise.

Read recentOpenings newest first, including learnerTurns. Compare the social action and the way it was expressed. Avoid replaying a familiar script with new nouns, including stock lead-ins or identical closing exchanges. Use assignment.interaction as a possible direction. Change it freely if this relationship or setting calls for a different response. Choose who initiates and who helps whom from the situation. Follow preferredOpener when it fits. Read recentSituations and categorySituations to avoid repeating a premise. Before writing, decide who knows what and who performs each action. For a misunderstanding, distinguish the original message from what the listener took it to mean. Check the natural interpretation from each person's position, then annotate the completed exchange.`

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
