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

func TestHomographicInflectionChecksTheWholeSpokenForm(t *testing.T) {
	db := lessontest.Lexicon(t)
	_, err := db.Exec(`INSERT INTO senses VALUES
 ('enter','ja','入る','enter','はいる'),('put','ja','入れる','put in','いれる');
 INSERT INTO forms VALUES ('入れない','','enter',-1),('はいれない','','enter',-1),
 ('入れない','','put',0),('いれない','','put',0);`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		sense, kana string
		conflict    bool
	}{
		{"enter", "はい", false}, {"put", "い", false}, {"put", "はい", true}, {"enter", "い", true},
	} {
		line := wire.Line{Text: "入れない", Uses: []wire.Usage{{Surface: "入れない", Sense: tc.sense, End: 4}}}
		if err := lesson.Align(&line, "[入|"+tc.kana+"]れない"); err != nil {
			t.Fatal(err)
		}
		err := lesson.CheckAlignedReading(t.Context(), db, "line", line)
		if (err != nil) != tc.conflict {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}

func TestPartialStemRequiresFullWrittenAndSpokenInflection(t *testing.T) {
	db := lessontest.Lexicon(t)
	_, err := db.Exec(`INSERT INTO senses VALUES ('enter','ja','入る','enter','はいる'),('put','ja','入れる','put in','いれる');
 INSERT INTO forms VALUES ('入れ','','put',-2),('いれ','','put',-2),
 ('入れない','','enter',-1),('はいれない','','enter',-1),('入れない','','put',0),('いれない','','put',0),('入れた','','put',0),('いれた','','put',0);`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		text, annotated string
		partial         bool
	}{
		{"入れないんですか？", "[入|はい]れないんですか？", true},
		{"入れない。", "[入|い]れない。", true},
		{"入れ方", "[入|い]れ[方|かた]", false},
		{"入れ、", "[入|い]れ、", false},
		{"入れたくない", "[入|い]れたくない", false},
		{"入れながら", "[入|い]れながら", false},
	} {
		line := wire.Line{Text: tc.text, Uses: []wire.Usage{{Surface: "入れ", End: 2, Lemma: "入れる", Sense: "put"}}}
		if err := lesson.Align(&line, tc.annotated); err != nil {
			t.Fatal(err)
		}
		err := lesson.CheckAlignedReading(t.Context(), db, "line", line)
		if tc.partial && (err == nil || !strings.Contains(err.Error(), "入れない")) || !tc.partial && err != nil {
			t.Errorf("%s: %v", tc.annotated, err)
		}
	}
}
