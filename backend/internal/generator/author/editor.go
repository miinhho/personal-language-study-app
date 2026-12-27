package author

import (
	"github.com/miinhho/personal-language-study-app/backend/internal/generator/plan"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
)

const editorInstructions = `Produce one corrected edition of the supplied prior dialogue. You are the copy editor. Keep its scene, objective and speaker roles except where a correction is required. The assigned category is fixed. Resolve every finding in feedback in one pass. For card corrections locate the actual words in the final text, even if feedback paraphrases them. Copy unaffected turns, vocabulary IDs, readings and cards verbatim. Make only the necessary linked changes to keep all fields consistent. Do not brainstorm a new premise or substitute another dialogue. Return the full edited JSON.`

// Edit receives only the assigned category, the manuscript and corrections.
// No opening preference or learner history can steer it toward a fresh scene.
func Edit(lang, category string, prior lesson.Draft, feedback string) (string, error) {
	return request{Catalog: lesson.Categories(), Lang: lang, Assignment: plan.Assignment{Category: category}, Prior: &prior, Feedback: feedback}.render(editorInstructions)
}
