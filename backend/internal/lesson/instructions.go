package lesson

// ReviewCards describes the same recall task to the writer and editor.
const ReviewCards = `A dictionary card prompts with the lemma. Its baseMeaning answers that prompt for the selected sense. For example, 買わない (買う) has baseMeaning 사다 and meaning 사지 않다. Remove negation introduced by inflection only, keeping any negative sense inherent to the lemma. The example pairs the original surface with its contextual meaning. A chunk prompts with its exact surface and has only meaning.`

// LineInstructions is the shared output contract for writing and correcting new dialogue.
func LineInstructions(lang string) string {
	if lang != "ja" {
		return "For English omit both reading and annotated."
	}
	return `For every Japanese line keep text plain and supply one annotated string. Omit reading. Copy text exactly, replacing each group with [original|hiragana]. For example, 今送るね。 becomes [今|いま][送|おく]るね。 Remove the brackets and readings mentally and verify the original spelling is unchanged. Never substitute dictionary kanji for kana in the original.
- Group all and only Han characters (including 々 and 〇), digits and Latin letters (0–9, A–Z, a–z and their fullwidth forms), and %％℃¥￥. Each label needs hiragana (ぁ–ゖ) and may also contain ー. Leave all other text unchanged outside groups, including okurigana, katakana, spaces and punctuation. For kana-only lines annotated equals text.
- Separate adjacent words at natural boundaries. Keep indivisible compounds such as [今日|きょう] together. Check the pronunciation of each occurrence in context, including inflections, numbers and counters (e.g. [1日|ついたち] for the first of the month, [1日|いちにち] for one day).
- Check every use and chunk, including nested cards. Quote surfaces and count UTF-16 offsets in plain text. No card may start or end inside a group. Read each card with its groups and literal kana to verify the spoken form in this sentence. Check each group independently: a correct total reading can still assign a sound to the wrong word. The learner may reveal just the pronunciation before the meaning.`
}
