package generator

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func contentTestLex(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec(`CREATE TABLE senses(id,lang,lemma,gloss,reading);
		CREATE TABLE forms(lemma,sense,ordinal);
		INSERT INTO senses VALUES ('bank','en','bank on','rely on',''),('train','en','train','rail vehicle',''),
		('arrive','ja','間に合う','arrive in time','まにあう');
		INSERT INTO forms VALUES ('trains','train',1);`)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func contentTestDraft(category string) Content {
	return Content{Title: "도움을 부탁할 때", Category: category, Situation: "친구에게 도움을 부탁하는 상황",
		Lines: []ContentLine{
			{Mine: true, Text: "I can bank on you.", Translation: "너를 믿고 의지할 수 있어.",
				Uses:   []ContentUse{{Surface: "bank on", Lemma: "bank on", Sense: "bank", Meaning: "의지하다"}},
				Chunks: []ContentChunk{{Surface: "bank on you", Meaning: "너를 믿고 의지하다"}}},
			{Text: "Sure.", Translation: "물론이지.", Uses: []ContentUse{}, Chunks: []ContentChunk{}},
		}}
}

func TestContentRangesUTF16(t *testing.T) {
	for _, tc := range []struct {
		text, quote string
		start       *int
		want        int
		ok          bool
	}{
		{"🚆 train train", "train", nil, 0, false},
		{"🚆 train train", "train", new(9), 9, true},
		{"🚆 train", "train", nil, 3, true},
		{"🚆 train", "train", new(1), 0, false},
		{"abc", "", nil, 0, false},
		{"abc", "bc", new(-1), 0, false},
	} {
		start, end, err := contentRange(tc.text, tc.quote, tc.start)
		if (err == nil) != tc.ok || (tc.ok && (start != tc.want || end != tc.want+len(tc.quote))) {
			t.Fatalf("%q %q: [%d,%d), %v", tc.text, tc.quote, start, end, err)
		}
	}
}

func TestContentValidation(t *testing.T) {
	lex := contentTestLex(t)
	category := categories()[0]
	c := contentTestDraft(category)
	p, err := c.practice(t.Context(), lex, "en", "p", 1, category)
	if err != nil {
		t.Fatal(err)
	}
	if p.Lines[0].Uses[0].Start != 6 || p.Lines[0].Chunks[0].Sense != "chunk:p:0:6:17" {
		t.Fatalf("unexpected resolved ranges: %+v", p.Lines[0])
	}
	projected := contentFromPractice(p)
	if _, err := projected.practice(t.Context(), lex, "en", "p", 1, category); err != nil {
		t.Fatalf("review projection did not round trip: %v", err)
	}
	for _, tc := range []struct {
		name string
		edit func(*Content)
	}{
		{"category", func(c *Content) { c.Category = "다른 분류" }},
		{"translation", func(c *Content) { c.Lines[0].Translation = "I can rely on you." }},
		{"wrong sense", func(c *Content) { c.Lines[0].Uses[0].Sense = "train" }},
		{"wrong surface", func(c *Content) { c.Lines[0].Chunks[0].Surface = "bank on me" }},
		{"no learner chunk", func(c *Content) { c.Lines[0].Mine = false; c.Lines[1].Mine = true }},
		{"duplicate range", func(c *Content) { c.Lines[0].Chunks[0].Surface = "bank on" }},
		{"English reading", func(c *Content) { c.Lines[0].Reading = "あ" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := contentTestDraft(category)
			tc.edit(&c)
			_, err := c.practice(t.Context(), lex, "en", "p", 1, category)
			var input *ContentError
			if !errors.As(err, &input) {
				t.Fatalf("expected input error, got %v", err)
			}
		})
	}
	if err := lex.Close(); err != nil {
		t.Fatal(err)
	}
	_, err = c.practice(t.Context(), lex, "en", "p", 1, category)
	var input *ContentError
	if err == nil || errors.As(err, &input) {
		t.Fatalf("database failure must remain an infrastructure error: %v", err)
	}
}

func TestContentJSONRequiresExplicitFields(t *testing.T) {
	raw, err := json.Marshal(contentTestDraft("일상"))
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
		var c Content
		if err := json.Unmarshal([]byte(bad), &c); err == nil {
			t.Fatalf("accepted invalid content: %s", bad)
		}
	}
}

func TestContractRepairReportsIndependentDefectsTogether(t *testing.T) {
	lex := contentTestLex(t)
	c := Content{Title: "電車", Tags: []string{"열차", "交通"}, Category: categories()[0], Situation: "역으로 가는 길",
		Lines: []ContentLine{
			{Mine: true, Text: "間に合うよ。", Translation: "시간에 맞출 수 있어.",
				Uses:   []ContentUse{{Surface: "間に合う", Lemma: "間に合う", Sense: "unknown", Meaning: "시간에 맞추다"}},
				Chunks: []ContentChunk{{Surface: "〜合うよ", Meaning: "시간에 맞출 수 있어"}}},
			{Text: "よかった。", Translation: "Great."},
		}}
	_, err := c.practice(t.Context(), lex, "ja", "p", 1, c.Category)
	var issue *ContentError
	if !errors.As(err, &issue) {
		t.Fatalf("expected repairable defects, got %v", err)
	}
	for _, detail := range []string{"title", "tags[1]", "lines[0].reading", "lines[0].uses[0]", "lines[0].chunks[0].surface",
		"〜合うよ", "間に合うよ。", "lines[1].translation", "lines[1].reading"} {
		if !strings.Contains(err.Error(), detail) {
			t.Errorf("missing %q in repair feedback: %v", detail, err)
		}
	}
	if err := lex.Close(); err != nil {
		t.Fatal(err)
	}
	_, err = c.practice(t.Context(), lex, "ja", "p", 1, c.Category)
	if err == nil || errors.As(err, &issue) {
		t.Fatalf("dictionary outage masked by earlier title or reading errors: %v", err)
	}
}

func TestContentJapaneseReading(t *testing.T) {
	lex := contentTestLex(t)
	category := categories()[0]
	c := Content{Title: "시간에 맞추기", Category: category, Situation: "역으로 가는 길",
		Lines: []ContentLine{
			{Mine: true, Text: "間に合うよ。", Reading: "まにあうよ。", Translation: "시간에 맞출 수 있어.",
				Uses:   []ContentUse{{Surface: "間に合う", Lemma: "間に合う", Sense: "arrive", Meaning: "시간에 맞추다"}},
				Chunks: []ContentChunk{{Surface: "間に合うよ", Meaning: "시간에 맞출 수 있어"}}},
			{Text: "よかった。", Reading: "よかった。", Translation: "다행이다.", Uses: []ContentUse{}, Chunks: []ContentChunk{}},
		}}
	if _, err := c.practice(t.Context(), lex, "ja", "p", 1, category); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"間に合うよ。", "", "まにgo"} {
		c.Lines[0].Reading = bad
		if _, err := c.practice(t.Context(), lex, "ja", "p", 1, category); err == nil {
			t.Fatalf("accepted non-kana reading %q", bad)
		}
	}
}

func TestParsePreservesWireImport(t *testing.T) {
	lex := contentTestLex(t)
	category := categories()[0]
	c := contentTestDraft(category)
	p, err := c.practice(t.Context(), lex, "en", "original", 123, category)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	imported, err := Parse(t.Context(), lex, strings.NewReader(string(raw)), "")
	if err != nil || imported.ID != p.ID || imported.CreatedAt != p.CreatedAt ||
		imported.Lines[0].Chunks[0] != p.Lines[0].Chunks[0] {
		t.Fatalf("import changed wire content: %+v, %v", imported, err)
	}
	for _, bad := range []string{
		strings.Replace(string(raw), `"start":6,`, "", 1),
		strings.Replace(string(raw), `"mine":false,`, "", 1),
		strings.Replace(string(raw), `"sense":"bank"`, `"sense":"train"`, 1),
		string(raw) + "{}",
	} {
		if _, err := Parse(t.Context(), lex, strings.NewReader(bad), ""); err == nil {
			t.Fatalf("accepted invalid import: %s", bad)
		}
	}
	if _, err := Parse(t.Context(), lex, strings.NewReader(string(raw)), "ja"); err == nil {
		t.Fatal("accepted a different requested language")
	}
}

func TestReviewSeesOnlyOriginalPhrases(t *testing.T) {
	c := contentTestDraft(categories()[0])
	c.Lines[0].Chunks[0].Surface = "Bank on you"
	p, err := c.practice(t.Context(), contentTestLex(t), "en", "p", 1, c.Category)
	if err != nil {
		t.Fatal(err)
	}
	chunk := p.Lines[0].Chunks[0]
	if chunk.Surface != "bank on you" || chunk.Lemma != chunk.Surface || contentFromPractice(p).Lines[0].Chunks[0].Surface != chunk.Surface {
		t.Fatal(chunk)
	}
	if _, _, _, err := phraseRange("Go go", "GO", nil); err == nil {
		t.Fatal("ambiguous quote")
	}
	if _, _, _, err := phraseRange("Go", "go", new(0)); err == nil {
		t.Fatal("explicit coordinates must match")
	}
	if lo, hi, q, err := phraseRange("🚆 go home", "Go home", nil); err != nil || lo != 3 || hi != 10 || q != "go home" {
		t.Fatal(lo, hi, q, err)
	}
}

func TestUnknownSenseProvidesActualDictionaryChoices(t *testing.T) {
	c := contentTestDraft(categories()[0])
	c.Lines[0].Uses[0].Sense = "invented"
	_, err := c.practice(t.Context(), contentTestLex(t), "en", "p", 1, c.Category)
	var issue *ContentError
	if !errors.As(err, &issue) || !strings.Contains(err.Error(), `"bank" "bank on" "rely on"`) {
		t.Fatal(err)
	}
}
