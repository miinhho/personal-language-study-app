package learner_test

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
)

func TestLearningStats(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "study.sqlite")
	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, `
        INSERT INTO situations VALUES(1,'demo','demo');
        INSERT INTO practices(id,lang,title,situation,created_at,fingerprint) VALUES
            ('p','ja','p',1,1,'p'),('q','ja','q',1,1,'q'),('r','ja','r',1,1,'r'),('s','ja','s',1,1,'s')`); err != nil {
		t.Fatal(err)
	}
	// Only the columns used by the read model. A newer device has a slower
	// clock, and its undo must win even when a later grade has an earlier at.
	events := []string{
		`{"kind":"completion","practiceId":"p","progress":{"completedAt":8000}}`,
		`{"kind":"position","practiceId":"q","progress":{"completedAt":8000}}`,
		`{"kind":"completion","practiceId":"r","progress":{"completedAt":8000}}`,
		`{"kind":"completion","practiceId":"s","progress":{"completedAt":8000}}`,
		`{"kind":"completion","practiceId":"s","stream":"next","sequence":1,"at":1000,"progress":{}}`,
		`{"kind":"collect","practiceId":"p","wordId":"w","source":{"line":0,"usage":{"sense":"lex"}}}`,
		`{"kind":"collect","practiceId":"p","wordId":"w","source":{"line":1,"usage":{"sense":"lex"}}}`,
		`{"kind":"collect","practiceId":"q","wordId":"w","source":{"line":2,"usage":{"sense":"lex"}}}`,
		`{"kind":"collect","practiceId":"s","wordId":"w","source":{"line":3,"usage":{"sense":"lex"}}}`,
		`{"kind":"collect","practiceId":"p","wordId":"x","source":{"usage":{"sense":"chunk:p"}}}`,
		`{"kind":"collect","practiceId":"p","wordId":"y","source":{"usage":{"sense":"manual:p"}}}`,
		`{"kind":"collect","practiceId":"r","wordId":"a","source":{"line":1,"usage":{"start":1,"end":3}},"kanji":{"glyph":"人"}}`,
		`{"kind":"collect","practiceId":"r","wordId":"b","source":{"line":1,"usage":{"start":1,"end":3}},"kanji":{"glyph":"口"}}`,
		`{"kind":"collect","practiceId":"r","wordId":"a","source":{"line":1,"usage":{"start":4,"end":5}},"kanji":{"glyph":"人"}}`,
		`{"kind":"grade","wordId":"w","rating":2,"stream":"next","sequence":2,"at":11000}`,
		`{"kind":"grade","wordId":"w","rating":4,"stream":"next","sequence":3,"at":10000}`,
		`{"kind":"grade","wordId":"a","rating":1,"stream":"next","sequence":4,"at":2000}`,
		`{"kind":"collect","lang":"en","practiceId":"other","wordId":"en","source":{"usage":{"sense":"lex"}}}`,
	}
	for i, e := range events {
		if !json.Valid([]byte(e)) {
			t.Fatalf("bad event %d", i)
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO events(id,received_at,payload) VALUES (?,1,json_patch('{"lang":"ja","at":8000}',?))`, i, e); err != nil {
			t.Fatal(err)
		}
	}
	reader, err := database.OpenReadOnly(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if _, err := reader.ExecContext(ctx, "DELETE FROM events"); err == nil {
		t.Fatal("report connection writable")
	}
	s, err := learner.LearningStats(ctx, reader, "ja")
	if err != nil {
		t.Fatal(err)
	}
	if s.Completed != 3 || s.Words.Total != 2 || s.Chunks.Total != 1 || s.Manual.Total != 1 ||
		s.Expressions.Mean == nil || *s.Expressions.Mean != 4.0/3 ||
		!maps.Equal(s.Expressions.Histogram, map[int]int{0: 1, 1: 1, 3: 1}) {
		t.Fatalf("completed practices: %+v", s)
	}
	if s.Kanji.Total != 2 || s.KanjiSources != 2 || s.KanjiSourcePairs != 3 {
		t.Fatalf("kanji sources: %+v", s)
	}
	if v := s.ExpressionReviews; v.CollectedCards != 3 || v.First != [4]int{0, 1, 0, 0} || v.Repeat != [4]int{0, 0, 0, 1} ||
		v.TimedFirst != 1 || v.MeanSeconds == nil || *v.MeanSeconds != 3 {
		t.Fatalf("reviews: %+v", v)
	}
	if v := s.KanjiReviews; v.CollectedCards != 2 || v.First != [4]int{1, 0, 0, 0} || v.TimedFirst != 0 || v.MeanSeconds != nil {
		t.Fatalf("kanji reviews: %+v", v)
	}
	en, err := learner.LearningStats(ctx, reader, "en")
	if err != nil || en.Completed != 0 || en.Words.Mean != nil || len(en.Words.Histogram) != 0 || en.ExpressionReviews.CollectedCards != 1 {
		t.Fatalf("no completed practices: %+v, %v", en, err)
	}
}
