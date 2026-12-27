package lesson_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
)

func TestReadingBoundariesAndSpellingEvidence(t *testing.T) {
	db := lessontest.Lexicon(t)
	ctx := t.Context()
	_, err := db.Exec(`INSERT INTO senses VALUES
        ('venue1','ja','会場','venue','かいじょう'), ('venue2','ja','会場','conference hall','かいじょう'),
        ('day','ja','明日','tomorrow','あした'), ('pot','ja','鉢植','potted plant','はちうえ'),
        ('guess','ja','見当','guess','けんとう'), ('find','ja','見当たる','be found','みあたる'),
        ('work','ja','仕事','work','しごと');
		INSERT INTO forms(lemma,reading,sense,ordinal) VALUES
		('会場','かいじょう','venue1',1),('会場','かいじょう','venue2',2),
		('明日','あした','day',1),('明日','あす','day',1),
		('鉢植','はちうえ','pot',1),('鉢植え','はちうえ','pot',1),
		('見当','けんとう','guess',1),('見当たらない','','find',0),
		('仕事','','work',0)`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		text, reading string
		mismatch      bool
	}{
		{"ここが会場です。", "ここがかいじょです。", true},
		{"会場はどこ？", "かいじょうびはどこ？", true},
		{"こちらが会場。", "こちらがかいじょ。", true},
		{"ここが会場です。", "ここがカイジョウです。", false},
		{"会場です。", "かいじょう です。", false},
		{"会場です。", "かいじょ　です。", true},
		{"会場です。", "かい じょう　です。", false},
		{"会場前です。", "かいじょうまえです。", false},
		{"明日です。", "みょうにちです。", false},
		{"鉢植えを", "はちうえを", false},
		{"見当たらない", "みあたらない", false},
		{"仕事です", "しごっとです", false},
		{"第2会場です", "だいにかいじょです", false},
		{"会場で話す", "かいでじょうではなす", false},
		{"山田です", "やまだです", false},
	} {
		err := lesson.CheckReading(ctx, db, "line.reading", tc.text, tc.reading)
		var defect *lesson.Defect
		if (err != nil) != tc.mismatch || (err != nil && (!errors.As(err, &defect) || defect.Path != "line.reading" || !strings.Contains(err.Error(), "かいじょう"))) {
			t.Errorf("%q / %q: %v", tc.text, tc.reading, err)
		}
	}
}

func TestKanaOnlyReading(t *testing.T) {
	for _, tc := range []struct {
		text, reading string
		valid         bool
	}{
		{"ありがとう。", "おはよう。", false},
		{"ありがとう。", "アリガトウ", true},
		{"あの、すみません。", "あの すみません", true},
		{"こんにちは。", "こんにちわ。", true},
		{"ここへ。", "ここえ。", true},
		{"コーヒーを。", "こおひいお。", true},
	} {
		if err := lesson.CheckReading(t.Context(), nil, "reading", tc.text, tc.reading); (err == nil) != tc.valid {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}

func TestReadingWithUnknownSpellingAndDamagedStorage(t *testing.T) {
	db := lessontest.Lexicon(t)
	check := func() error {
		return lesson.CheckReading(t.Context(), db, "reading", "本日です", "ほんじつです")
	}
	if err := check(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DROP TABLE forms"); err != nil {
		t.Fatal(err)
	}
	var issue *lesson.Defect
	if err := check(); err == nil || errors.As(err, &issue) {
		t.Fatalf("database error treated as content: %v", err)
	}
}

func TestReadingWithPinnedDictionary(t *testing.T) {
	db := lessontest.LocalLexicon(t)
	if err := lesson.CheckReading(t.Context(), db, "reading", "七時です。", "ななじです。"); err != nil {
		t.Fatal(err)
	}
	const text = "かしこまりました。では通常コースでお預かりします。受け取りは来週の金曜です。"
	const good = "かしこまりました。ではつうじょうコースでおあずかりします。うけとりはらいしゅうのきんようです。"
	if err := lesson.CheckReading(t.Context(), db, "reading", text, good); err != nil {
		t.Fatal(err)
	}
	bad := strings.Replace(good, "きんよう", "きんようび", 1)
	if err := lesson.CheckReading(t.Context(), db, "reading", text, bad); err == nil || !strings.Contains(err.Error(), "金曜") {
		t.Fatalf("missed expansion: %v", err)
	}
}
