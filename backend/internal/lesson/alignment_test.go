package lesson_test

import (
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestAnnotationMustKeepWrittenKana(t *testing.T) {
	line := wire.Line{Text: "もうすぐ着く。"}
	err := lesson.Align(&line, "もう[直|すぐ][着|つ]く。")
	if err == nil || !strings.Contains(err.Error(), "Replace [直|すぐ] with literal \"すぐ\"") {
		t.Fatal("the editor needs the mismatched quote and original kana", err)
	}
	if err := lesson.Align(&line, "もうすぐ[着|つ]く。"); err != nil || line.Reading != "もうすぐつく。" {
		t.Fatal(line, err)
	}
}

func TestWordAnnotationRequiresExactLiteralKana(t *testing.T) {
	line := wire.Line{Text: "🚆 お届けします。"}
	if err := lesson.Align(&line, "🚆 [お届け|おとどけ]します。"); err != nil {
		t.Fatal(err)
	}
	if line.Reading != "🚆 おとどけします。" || len(line.Ruby) != 1 || line.Ruby[0] != (wire.Ruby{Start: 4, End: 5, Kana: "とど"}) {
		t.Fatal(line)
	}
	for _, bad := range []string{"🚆 [お届け|とどけ]します。", "🚆 [お届け|おとど]します。", "🚆 [お届け|おけ]します。"} {
		if lesson.Align(&line, bad) == nil {
			t.Fatal(bad)
		}
	}
	if lesson.Align(&wire.Line{Text: "取り出す"}, "[取り出す|とりだす]") == nil {
		t.Fatal("internal kana are not a reliable boundary between two stems")
	}
}

func TestAlignedDictionaryEvidence(t *testing.T) {
	db := lessontest.Lexicon(t)
	_, err := db.Exec(`INSERT INTO senses VALUES
        ('one','ja','一','one','いち'),('together','ja','一緒','together','いっしょ'),
        ('seven-hour','ja','７時','seven oclock','しちじ'),
        ('minute','ja','分','minute','ふん'),('hall','ja','会場','venue','かいじょう');
        INSERT INTO forms VALUES ('一','いち','one',1), ('一緒','いっしょ','together',1), ('七時','しちじ','seven-hour',1),
        ('分','ふん','minute',1),('会場','かいじょう','hall',1);
        INSERT INTO usage_hints VALUES ('one','numeric','','');`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		text, annotated string
		uses            []wire.Usage
		valid           bool
	}{
		{"🚆 会場です。", "🚆 [会場|かいじょう]です。", nil, true},
		{"🚆 会場です。", "🚆 [会場|かいじょ]です。", nil, false},
		{"第2会場", "[第|だい][2|に][会場|かいじょ]", nil, false},
		{"今夜一緒に", "[今夜|こんや][一緒|いちしょ]に", []wire.Usage{{Start: 2, End: 4, Surface: "一緒", Sense: "together"}}, false},
		{"七時です。", "[七時|ななじ]です。", []wire.Usage{{Start: 0, End: 2, Surface: "七時", Sense: "seven-hour"}}, true},
		{"3分", "[3|さん][分|ぷん]", []wire.Usage{{Start: 1, End: 2, Surface: "分", Sense: "minute"}}, true},
	} {
		line := wire.Line{Text: tc.text, Uses: tc.uses}
		if err := lesson.Align(&line, tc.annotated); err != nil {
			t.Fatal(err)
		}
		if err := lesson.CheckAlignedReading(t.Context(), db, "annotated", line); (err == nil) != tc.valid {
			t.Errorf("%s: %v", tc.annotated, err)
		}
	}
}
