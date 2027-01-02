package lesson_test

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
)

func TestGeneratedCategoriesHaveAndroidCovers(t *testing.T) {
	raw, err := os.ReadFile("../../../contracts/category-covers.json")
	if err != nil {
		t.Fatal(err)
	}
	var covers map[string]string
	if err := json.Unmarshal(raw, &covers); err != nil {
		t.Fatal(err)
	}
	lex := lessontest.Lexicon(t)
	for _, label := range lesson.Categories() {
		p, err := lessontest.Draft(label).Practice(t.Context(), lex, "en", "p", 1, label)
		if err != nil {
			t.Fatalf("%q: %v", label, err)
		}
		if covers[p.Category] == "" {
			t.Fatalf("missing cover or duplicate category %q", p.Category)
		}
		delete(covers, p.Category)
	}
	if len(covers) != 0 {
		t.Fatalf("covers outside the generation catalog: %v", covers)
	}
}

func TestContentRangesUTF16(t *testing.T) {
	for _, tc := range []struct {
		text, quote string
		start       *int
		want, end   int
		ok          bool
	}{
		{"🚆 train train", "train", nil, 0, 5, false},
		{"🚆 train train", "train", new(9), 9, 14, true},
		{"🚆 train", "train", nil, 3, 8, true},
		{"🚆 train", "train", new(1), 0, 5, false},
		{"🚆急いで", "急いで", nil, 2, 5, true},
		{"Hi 🚆", "🚆", nil, 3, 5, true},
		{"abc", "", nil, 0, 0, false},
		{"abc", "bc", new(-1), 0, 0, false},
	} {
		start, end, err := lesson.QuoteRange(tc.text, tc.quote, tc.start)
		if (err == nil) != tc.ok || (tc.ok && (start != tc.want || end != tc.end)) {
			t.Fatalf("%q %q: [%d,%d), %v", tc.text, tc.quote, start, end, err)
		}
	}
}

func TestContentValidation(t *testing.T) {
	lex := lessontest.Lexicon(t)
	category := lesson.Categories()[0]
	c := lessontest.Draft(category)
	p, err := c.Practice(t.Context(), lex, "en", "p", 1, category)
	if err != nil {
		t.Fatal(err)
	}
	if p.Lines[0].Uses[0].Start != 6 || p.Lines[0].Chunks[0].Sense != "chunk:p:0:6:17" {
		t.Fatalf("unexpected resolved ranges: %+v", p.Lines[0])
	}
	projected := lesson.FromPractice(p)
	if _, err := projected.Practice(t.Context(), lex, "en", "p", 1, category); err != nil {
		t.Fatalf("review projection did not round trip: %v", err)
	}
	for _, tc := range []struct {
		name string
		edit func(*lesson.Draft)
	}{
		{"category", func(c *lesson.Draft) { c.Category = "다른 분류" }},
		{"translation", func(c *lesson.Draft) { c.Lines[0].Translation = "I can rely on you." }},
		{"missing base meaning", func(c *lesson.Draft) { c.Lines[0].Uses[0].BaseMeaning = "" }},
		{"wrong sense", func(c *lesson.Draft) { c.Lines[0].Uses[0].Sense = "train" }},
		{"wrong surface", func(c *lesson.Draft) { c.Lines[0].Chunks[0].Surface = "bank on me" }},
		{"only partner has a chunk", func(c *lesson.Draft) {
			c.Lines[0].Chunks = []lesson.Chunk{}
			c.Lines[1].Chunks = []lesson.Chunk{{Surface: "Sure.", Meaning: "물론이지."}}
		}},
		{"only partner has a dictionary use", func(c *lesson.Draft) {
			c.Lines[1].Text = "You can bank on me."
			c.Lines[1].Translation = "나를 믿어도 돼."
			c.Lines[1].Uses, c.Lines[0].Uses = c.Lines[0].Uses, []lesson.Use{}
		}},
		{"duplicate range", func(c *lesson.Draft) { c.Lines[0].Chunks[0].Surface = "bank on" }},
		{"English reading", func(c *lesson.Draft) { c.Lines[0].Reading = "あ" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := lessontest.Draft(category)
			tc.edit(&c)
			_, err := c.Practice(t.Context(), lex, "en", "p", 1, category)
			var input *lesson.Defect
			if !errors.As(err, &input) {
				t.Fatalf("expected input error, got %v", err)
			}
		})
	}
	if err := lex.Close(); err != nil {
		t.Fatal(err)
	}
	_, err = c.Practice(t.Context(), lex, "en", "p", 1, category)
	var input *lesson.Defect
	if err == nil || errors.As(err, &input) {
		t.Fatalf("database failure must remain an infrastructure error: %v", err)
	}
}

func TestContentJSONRequiresExplicitFields(t *testing.T) {
	raw, err := json.Marshal(lessontest.Draft("일상"))
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		strings.Replace(string(raw), `"mine":false,`, "", 1),
		strings.Replace(string(raw), `"mine":false`, `"mine":null`, 1),
		strings.Replace(string(raw), `"mine":false`, `"mine":false,"mine":true`, 1),
		strings.Replace(string(raw), `"surface":"bank on"`, `"surface":"bank on","extra":1`, 1),
		strings.Replace(string(raw), `"chunks":[]`, `"chunks":null`, 1),
	} {
		var c lesson.Draft
		if err := json.Unmarshal([]byte(bad), &c); err == nil {
			t.Fatalf("accepted invalid content: %s", bad)
		}
	}
}

func TestContractRepairReportsIndependentDefectsTogether(t *testing.T) {
	lex := lessontest.Lexicon(t)
	c := lesson.Draft{Title: "電車", Tags: []string{"열차", "交通"}, Category: lesson.Categories()[0], Situation: "역으로 가는 길",
		Lines: []lesson.Line{
			{Mine: true, Text: "間に合うよ。", Translation: "시간에 맞출 수 있어.",
				Uses:   []lesson.Use{{Surface: "間に合う", Lemma: "間に合う", Sense: "unknown", Meaning: "시간에 맞추다"}},
				Chunks: []lesson.Chunk{{Surface: "〜合うよ", Meaning: "시간에 맞출 수 있어"}}},
			{Text: "よかった。", Translation: "Great."},
		}}
	_, err := c.Practice(t.Context(), lex, "ja", "p", 1, c.Category)
	var issue *lesson.Defect
	if !errors.As(err, &issue) {
		t.Fatalf("expected repairable defects, got %v", err)
	}
	for _, detail := range []string{"title", "tags[1]", "line 1.annotated", "line 1.uses[0]", "line 1.chunks[0].surface",
		"〜合うよ", "間に合うよ。", "line 2.translation", "line 2.annotated"} {
		if !strings.Contains(err.Error(), detail) {
			t.Errorf("missing %q in repair feedback: %v", detail, err)
		}
	}
	if err := lex.Close(); err != nil {
		t.Fatal(err)
	}
	_, err = c.Practice(t.Context(), lex, "ja", "p", 1, c.Category)
	if err == nil || errors.As(err, &issue) {
		t.Fatalf("dictionary outage masked by earlier title or reading errors: %v", err)
	}
}

func TestContentJapaneseReading(t *testing.T) {
	lex := lessontest.Lexicon(t)
	category := lesson.Categories()[0]
	c := lesson.Draft{Title: "시간에 맞추기", Category: category, Situation: "역으로 가는 길",
		Lines: []lesson.Line{
			{Mine: true, Text: "間に合うよ。", Annotated: "[間|ま]に[合|あ]うよ。", Translation: "시간에 맞출 수 있어.",
				Uses:   []lesson.Use{{Surface: "間に合う", Lemma: "間に合う", Sense: "arrive", Meaning: "시간에 맞추다", BaseMeaning: "시간에 맞추다"}},
				Chunks: []lesson.Chunk{{Surface: "間に合うよ", Meaning: "시간에 맞출 수 있어"}}},
			{Text: "よかった。", Annotated: "よかった。", Translation: "다행이다.", Uses: []lesson.Use{}, Chunks: []lesson.Chunk{}},
		}}
	if _, err := c.Practice(t.Context(), lex, "ja", "p", 1, category); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"間に合うよ。", "", "まにgo", "[間|あいだ]に[合|あ]うよ。", "[間|ま]に[合|あ]うぞ。"} {
		c.Lines[0].Annotated = bad
		if _, err := c.Practice(t.Context(), lex, "ja", "p", 1, category); err == nil {
			t.Fatalf("accepted non-kana reading %q", bad)
		}
	}
}

func TestReviewSeesOnlyOriginalPhrases(t *testing.T) {
	c := lessontest.Draft(lesson.Categories()[0])
	c.Lines[0].Chunks[0].Surface = "Bank on you"
	p, err := c.Practice(t.Context(), lessontest.Lexicon(t), "en", "p", 1, c.Category)
	if err != nil {
		t.Fatal(err)
	}
	chunk := p.Lines[0].Chunks[0]
	if chunk.Surface != "bank on you" || chunk.Lemma != chunk.Surface || lesson.FromPractice(p).Lines[0].Chunks[0].Surface != chunk.Surface {
		t.Fatal(chunk)
	}
}

func TestUnknownSenseProvidesActualDictionaryChoices(t *testing.T) {
	c := lessontest.Draft(lesson.Categories()[0])
	c.Lines[0].Uses[0].Sense = "invented"
	_, err := c.Practice(t.Context(), lessontest.Lexicon(t), "en", "p", 1, c.Category)
	var issue *lesson.Defect
	if !errors.As(err, &issue) || !strings.Contains(err.Error(), `"bank" "bank on" "rely on"`) {
		t.Fatal(err)
	}
}

func TestDictionaryMeaningsStayWithTheirOccurrences(t *testing.T) {
	db := lessontest.Lexicon(t)
	_, err := db.Exec(`INSERT INTO senses VALUES ('guide','en','train','teach','');
 INSERT INTO forms VALUES ('trained','','guide',0);`)
	if err != nil {
		t.Fatal(err)
	}
	d := lessontest.Draft("교통")
	d.Lines[0].Text = "I trained on two trains."
	d.Lines[0].Uses = []lesson.Use{
		{Surface: "trained", Lemma: "train", Sense: "guide", Meaning: "훈련했다", BaseMeaning: "훈련하다"},
		{Surface: "trains", Lemma: "train", Sense: "train", Meaning: "기차들", BaseMeaning: "기차"},
	}
	d.Lines[0].Chunks = []lesson.Chunk{{Surface: "two trains", Meaning: "기차 두 대"}}
	p, err := d.Practice(t.Context(), db, "en", "p", 1, d.Category)
	if err != nil {
		t.Fatal(err)
	}
	got := lesson.FromPractice(p).Lines[0].Uses
	for i, want := range d.Lines[0].Uses {
		if got[i].Meaning != want.Meaning || got[i].BaseMeaning != want.BaseMeaning {
			t.Fatal(got)
		}
	}
	d.Lines[0].Uses[0].BaseMeaning = "teach"
	if _, err := d.Practice(t.Context(), db, "en", "p", 1, d.Category); err == nil {
		t.Fatal("accepted an untranslated gloss")
	}
}
