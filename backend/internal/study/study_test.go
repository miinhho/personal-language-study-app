package study_test

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"slices"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/grammar"
	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
	"github.com/miinhho/personal-language-study-app/backend/internal/study"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func fixture(t *testing.T) wire.Practice {
	t.Helper()
	raw, err := os.ReadFile("../../../contracts/practice-study-ja.json")
	if err != nil {
		t.Fatal(err)
	}
	var p wire.Practice
	if err := json.Unmarshal(raw, &p, json.RejectUnknownMembers(true)); err != nil {
		t.Fatal(err)
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestStudyWire(t *testing.T) {
	p := fixture(t)
	want, _ := json.Marshal(p.Study)
	got, err := study.Build(t.Context(), nil, p)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(got)
	if err != nil || !bytes.Equal(raw, want) {
		t.Fatalf("different study payload %s %v", raw, err)
	}
	for name, edit := range map[string]func(*wire.StudyLine){
		"split ruby":           func(l *wire.StudyLine) { l.Pieces = []wire.Piece{{Start: 3, End: 4}, {Start: 4, End: 10}} },
		"split chunk":          func(l *wire.StudyLine) { l.Pieces = []wire.Piece{{Start: 3, End: 5}, {Start: 5, End: 10}} },
		"surrogate":            func(l *wire.StudyLine) { l.Pieces[0].Start = 1 },
		"missing kana":         func(l *wire.StudyLine) { l.Pieces[1].End = 8 },
		"wrong sense":          func(l *wire.StudyLine) { l.Uses[0].Sense = "other" },
		"wrong glyph position": func(l *wire.StudyLine) { l.Glyphs[0].Start = 2 },
		"wrong reading":        func(l *wire.StudyLine) { l.Chunks[0].Reading = "きょう" },
	} {
		t.Run(name, func(t *testing.T) {
			changed := fixture(t)
			edit(&changed.Study.Lines[0])
			if changed.Validate() == nil {
				t.Fatal("accepted damaged material")
			}
		})
	}
}

func TestDictionaryAndOccurrence(t *testing.T) {
	db := lessontest.Lexicon(t)
	if _, err := db.Exec("INSERT INTO senses VALUES(4,'go','ja','行く','to go','いく'),(5,'row','ja','行','line','ぎょう')"); err != nil {
		t.Fatal(err)
	}
	p := fixture(t)
	p.Study = nil
	p.Lines[0] = wire.Line{Mine: true, Text: "今日も行かなかった。", Translation: "오늘도 가지 않았다.", Reading: "きょうもいかなかった。",
		Ruby:   wire.Rubies{{Start: 0, End: 2, Kana: "きょう"}, {Start: 3, End: 4, Kana: "い"}},
		Uses:   []wire.Usage{{Start: 3, End: 9, Surface: "行かなかった", Lemma: "行く", Sense: "go", BaseMeaning: "가다", Meaning: "가지 않았다"}},
		Chunks: []wire.Usage{{Start: 0, End: 3, Surface: "今日も", Lemma: "今日も", Sense: wire.ChunkSense(p.ID, 0, 0, 3), Meaning: "오늘도"}}}
	s, err := study.Build(t.Context(), db, p)
	if err != nil {
		t.Fatal(err)
	}
	l := s.Lines[0]
	item := l.Uses[0]
	if item.Reading != "いかなかった" || item.LemmaReading != "いく" || item.BaseMeaning != "가다" || !slices.Equal(item.Glyphs, []string{"行"}) || !slices.Equal(l.Pieces, []wire.Piece{{Start: 0, End: 3}, {Start: 3, End: 10}}) {
		t.Fatalf("unexpected study line %+v", l)
	}
	p.Lines[0].Uses[0].Sense = "row"
	s, err = study.Build(t.Context(), db, p)
	if err != nil || s.Lines[0].Uses[0].LemmaReading != "" {
		t.Fatalf("inferred a reading from another lemma %v %v", s, err)
	}
}

func TestTextbookMaterial(t *testing.T) {
	p, err := grammar.Lookup("grammar_topic_v1")
	if err != nil || p.Study == nil {
		t.Fatal(err)
	}
	today := p.Study.Lines[1].Uses[0]
	if today.Reading != "きょう" || today.BaseMeaning != "오늘" || !slices.Equal(today.Glyphs, []string{"今", "日"}) || p.Lines[1].Uses[0].BaseMeaning != "" {
		t.Fatal(today)
	}
}

func TestEnglishOverlappingPhrases(t *testing.T) {
	raw, err := os.ReadFile("../../../contracts/practice.json")
	if err != nil {
		t.Fatal(err)
	}
	var p wire.Practice
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	s, err := study.Build(t.Context(), nil, p)
	if err != nil || s != nil {
		t.Fatalf("incomplete legacy must stay eligible for backfill %v %v", s, err)
	}
	p.Lines[0].Uses[0].BaseMeaning = "제시간에 도착하다"
	p.Study, err = study.Build(t.Context(), nil, p)
	if err != nil || p.Study == nil {
		t.Fatal(err)
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := p.Study.Lines[0].Pieces; !slices.Equal(got, []wire.Piece{{Start: 3, End: 6}, {Start: 7, End: 9}, {Start: 10, End: 18}}) {
		t.Fatal(got)
	}
}

func TestHeadwordGlyphsPrecedeAlternateSpellings(t *testing.T) {
	p := fixture(t)
	p.Study = nil
	p.Lines[0] = wire.Line{Mine: true, Text: "席が空いている。", Translation: "자리가 비어 있다.", Reading: "せきがあいている。",
		Ruby: wire.Rubies{{Start: 0, End: 1, Kana: "せき"}, {Start: 2, End: 3, Kana: "あ"}},
		Uses: []wire.Usage{{Start: 2, End: 5, Surface: "空いて", Lemma: "開く", Sense: "vacant", BaseMeaning: "비다", Meaning: "비어"}}}
	s, err := study.Build(t.Context(), nil, p)
	if err != nil {
		t.Fatal(err)
	}
	line := s.Lines[0]
	if !slices.Equal(line.Uses[0].Glyphs, []string{"開", "空"}) || !slices.Equal(line.Glyphs, []wire.Glyph{{Start: 0, Glyph: "席"}, {Start: 2, Glyph: "空"}}) {
		t.Fatal(line)
	}
	repeated := wire.Usage{Lemma: "取引先", Surface: "取り引き先"}
	if got := wire.CardGlyphs("ja", repeated); !slices.Equal(got, []string{"取", "引", "先"}) {
		t.Fatal(got)
	}
}
