package review

import (
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
)

func TestChangingWordingKeepsSurvivingCardsAndRecomputesOffsets(t *testing.T) {
	lex := lessontest.Lexicon(t)
	draft := lesson.Draft{Lines: []lesson.Line{{
		Text: "Two trains.", Translation: "기차 두 대.",
		Uses:   []lesson.Use{{Surface: "trains", Start: new(4), Lemma: "train", Sense: "train", Meaning: "기차들"}},
		Chunks: []lesson.Chunk{{Surface: "Two trains", Meaning: "기차 두 대"}},
	}}}
	change := func(line string) (Verdict, error) {
		return Resolve(t.Context(), lex, "en", draft, `{"decision":"correct","reason":"조정","changes":{"lines":[{"line":1,`+line+`}]}}`)
	}
	report, err := change(`"text":"🚆 Two trains!","translation":"기차 두 대야!","cards":[{"surface":"trains","meaning":"기차"}]`)
	if err != nil {
		t.Fatal(err)
	}
	got := report.Draft.Lines[0]
	if len(got.Chunks) != 1 || got.Chunks[0].Surface != "Two trains" || len(got.Uses) != 1 || got.Uses[0].Sense != "train" || got.Uses[0].Meaning != "기차" {
		t.Fatal(got)
	}
	if lo, _, err := lesson.CardRange("en", got.Text, got.Uses[0].Surface, got.Uses[0].Start); err != nil || lo != 7 {
		t.Fatal(lo, err)
	}
	for _, bad := range []string{
		`"text":"Two trains and three trains.","translation":"기차 두 대와 세 대."`,
		`"text":"Two buses.","translation":"버스 두 대.","cards":[]`,
		`"resetCards":true,"cards":[]`,
		`"cards":[{"surface":"trains","meaning":"기차"},{"surface":"Two trains","gloss":"invalid","meaning":"기차 두 대"}]`,
		`"cards":[{"surface":"trains","remove":true},{"surface":"trains","meaning":"기차"}]`,
	} {
		if _, err := change(bad); err == nil {
			t.Error("accepted", bad)
		}
	}
	if u := draft.Lines[0].Uses[0]; u.Meaning != "기차들" || *u.Start != 4 || draft.Lines[0].Text != "Two trains." {
		t.Fatal("checkpoint changed", draft)
	}
}

func TestRepairBadQuoteDoesNotEraseOtherCards(t *testing.T) {
	d := lesson.Draft{Lines: []lesson.Line{{Text: "間に合う？", Annotated: "[間|ま]に[合|あ]う？",
		Uses:   []lesson.Use{{Surface: "間に合う", Sense: "arrive", Lemma: "間に合う", Meaning: "시간에 맞추다"}},
		Chunks: []lesson.Chunk{{Surface: "〜に合う", Meaning: "맞추다"}}}}}
	v, err := Resolve(t.Context(), nil, "ja", d, `{"decision":"correct","reason":"원문 일치","changes":{"lines":[{"line":1,"cards":[{"surface":"〜に合う","remove":true},{"surface":"間に合う？","meaning":"시간 맞출 수 있어?"}]}]}}`)
	if err != nil {
		t.Fatal(err)
	}
	l := v.Draft.Lines[0]
	if len(l.Uses) != 1 || l.Uses[0].Sense != "arrive" || len(l.Chunks) != 1 || l.Chunks[0].Surface != l.Text || l.Annotated != d.Lines[0].Annotated {
		t.Fatal(l)
	}
	if _, err := Resolve(t.Context(), nil, "ja", d, `{"decision":"correct","reason":"범위 수정","changes":{"lines":[{"line":1,"cards":[{"surface":"ない","remove":true}]}]}}`); err == nil || !strings.Contains(err.Error(), "line 1") {
		t.Fatal(err)
	}
}

func TestDeduplicationMustKeepAnAnswer(t *testing.T) {
	d := lesson.Draft{Lines: []lesson.Line{{Text: "荷物を預けます。",
		Uses:   []lesson.Use{{Surface: "預けます", Start: new(3), Lemma: "預ける", Meaning: "맡깁니다"}},
		Chunks: []lesson.Chunk{{Surface: "預けます", Meaning: "맡길게요"}}}}}
	edit := func(fields string) (Verdict, error) {
		return Resolve(t.Context(), nil, "ja", d, `{"decision":"correct","reason":"중복 정리","changes":{"lines":[{"line":1,"cards":[{"surface":"預けます",`+fields+`}]}]}}`)
	}
	if _, err := edit(`"remove":true`); err == nil || !strings.Contains(err.Error(), "multiple cards") {
		t.Fatal(err)
	}
	const moved = `{"decision":"correct","reason":"수정","changes":{"lines":[{"line":1,"text":"今、荷物を預けます。","translation":"지금 짐을 맡깁니다.","annotated":"[今|いま]、[荷物|にもつ]を[預|あず]けます。","cards":[{"surface":"預けます","remove":true}]}]}}`
	if _, err := Resolve(t.Context(), nil, "ja", d, moved); err == nil || !strings.Contains(err.Error(), "multiple cards") {
		t.Fatal(err)
	}
	v, err := edit(`"meaning":"맡깁니다","chunk":true`)
	if err != nil {
		t.Fatal(err)
	}
	line := v.Draft.Lines[0]
	if len(line.Uses) != 0 || len(line.Chunks) != 1 || line.Chunks[0].Meaning != "맡깁니다" {
		t.Fatal(line)
	}
}
