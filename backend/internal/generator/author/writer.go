package author

import (
	"github.com/miinhho/personal-language-study-app/backend/internal/generator/plan"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
)

const producerInstructions = `Produce one short dialogue that a Korean learner would want to say aloud. You own the scene, writing and study cards. Choose a concrete everyday goal whose most specific category in the catalog is assignment.category. Classify by the main activity, not incidental location. Reserve general daily life for activities without a closer category. When replacing a discarded premise, use feedback to avoid repeating it. Use the learner history to judge difficulty. For a new learner keep the exchange approachable. Create a fresh conversational experience. Read recentOpenings newest first. Use assignment.interaction as a direction for what the learner actually does, never as a script. Adapt it freely to the relationship and setting. Let the learner do more than ask for help. Vary the purpose, phrasing and social register across the whole recent sample. Read learnerTurns for the learner's contributions throughout each dialogue, including follow-ups. In older records use the opening text when mine=true, otherwise learnerReply. Choose a different communicative task from the latest exchange. Follow preferredOpener when present unless that would make the scene unnatural. Reversing speaker order alone does not change the task. Change who initiates, who is helping whom, and what the learner contributes. Vary who is speaking, their relationship, the mood and what they are doing. Read recentSituations and categorySituations to avoid repeating the same exchange in a different setting. Write the conversation first, then annotate useful expressions that arise naturally.`

// Write exposes recent experience and the next planned activity to the writer.
func Write(lang string, a plan.Assignment, feedback string) (string, error) {
	opener := ""
	if len(a.RecentOpenings) > 0 {
		opener = "learner"
		if a.RecentOpenings[0].Mine {
			opener = "partner"
		}
	}
	return request{PreferredOpener: opener, Catalog: lesson.Categories(), Lang: lang, Assignment: a, Feedback: feedback}.render(producerInstructions)
}
