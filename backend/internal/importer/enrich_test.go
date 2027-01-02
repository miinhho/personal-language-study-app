package importer

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/generator/review"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestJapaneseEnrichmentKeepsPublishedReadings(t *testing.T) {
	ctx, lex := t.Context(), lessontest.Lexicon(t)
	if _, err := lex.Exec(`INSERT INTO senses VALUES
		(11,'ja:send','ja','送る','send','おくる'),(12,'ja:now','ja','今','now','いま');
		INSERT INTO forms VALUES ('送る','おくる',11,1),('今','いま',12,1)`); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile("../../../contracts/practice-ja-v2.json")
	if err != nil {
		t.Fatal(err)
	}
	p, err := Parse(ctx, lex, bytes.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "study.sqlite")
	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := publication.Save(ctx, db, p); err != nil {
		t.Fatal(err)
	}
	edit := lesson.FromPractice(p)
	edit.Lines[0].Uses = append(edit.Lines[0].Uses, lesson.Use{Surface: "今", Lemma: "今", Sense: "ja:now", Meaning: "지금", BaseMeaning: "지금"})
	next, err := enrichedPractice(ctx, lex, p, edit)
	if err != nil {
		t.Fatal(err)
	}
	// The overall reading still matches if a sound moves between adjacent words.
	original := next.Lines[0].Ruby
	next.Lines[0].Ruby = wire.Rubies{{Start: 3, End: 4, Kana: "い"}, {Start: 4, End: 5, Kana: "まおく"}}
	if err := next.Validate(); err != nil {
		t.Fatal(err)
	}
	changed, err := json.Marshal(next)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(ctx, lex, bytes.NewReader(changed)); err == nil {
		t.Fatal("import ignored a mismatch with the selected dictionary reading")
	}
	if err := publication.SaveEnriched(ctx, db, p, next); err == nil {
		t.Fatal("enrichment changed the reading of a word")
	}
	next.Lines[0].Ruby = original
	if err := publication.SaveEnriched(ctx, db, p, next); err != nil {
		t.Fatal(err)
	}
	restored := filepath.Join(dir, "restored.sqlite")
	if err := database.Restore(ctx, path, restored); err != nil {
		t.Fatal(err)
	}
	copyDB, err := database.Open(ctx, restored)
	if err != nil {
		t.Fatal(err)
	}
	defer copyDB.Close()
	for _, id := range []string{p.ID, next.ID} {
		var raw []byte
		var reading string
		if err := copyDB.QueryRow(`SELECT o.payload, u.reading FROM outbox o JOIN utterances u ON o.id=u.practice
			WHERE u.line=0 AND o.id=?`, id).Scan(&raw, &reading); err != nil {
			t.Fatal(err)
		}
		got, err := Parse(ctx, lex, bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		want := wire.Rubies{{Start: 3, End: 4, Kana: "いま"}, {Start: 4, End: 5, Kana: "おく"}}
		if reading != "🚆 いまおくるね。" || got.Lines[0].Reading != reading ||
			!slices.Equal(got.Lines[0].Ruby, want) || got.Lines[1].Ruby == nil {
			t.Fatalf("lost Japanese readings in stored practice %s: %s", got.ID, raw)
		}
	}
}

func TestEnrichPublishesNewImmutablePracticeOnce(t *testing.T) {
	ctx := t.Context()
	lex := lessontest.Lexicon(t)
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "destination.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	category := lesson.Categories()[0]
	draft := lessontest.Draft(category)
	draft.Lines[1].Text, draft.Lines[1].Translation = "Catch the train.", "기차를 타."
	p, err := draft.Practice(ctx, lex, "en", "old", 123, category)
	if err != nil {
		t.Fatal(err)
	}
	src, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	importWith := func(v review.Verdict) error {
		return Enrich(ctx, db, lex, bytes.NewReader(src), func(context.Context, string) (string, error) {
			calls++
			raw, err := json.Marshal(v)
			return string(raw), err
		})
	}
	if err := importWith(review.Verdict{Decision: review.Reject, Reason: "ambiguous"}); err == nil || calls != 1 {
		t.Fatal(err, calls)
	}
	if err := publication.Save(ctx, db, p); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE outbox SET acked_at=678 WHERE id=?", p.ID); err != nil {
		t.Fatal(err)
	}
	oldSrc := src
	altered := p
	altered.Title = "다른 제목"
	src, err = json.Marshal(altered)
	if err != nil {
		t.Fatal(err)
	}
	if err := importWith(review.Verdict{Decision: review.Approve}); err == nil || calls != 1 {
		t.Fatal(err, calls)
	}
	src = oldSrc
	draft.Lines[1].Uses = []lesson.Use{{Surface: "train", Lemma: "train", Sense: "train", Meaning: "기차", BaseMeaning: "기차"}}
	v := review.Verdict{Decision: review.Correct, Reason: "add train", Draft: &draft}
	if err := importWith(v); err != nil || calls != 2 {
		t.Fatal(err, calls)
	}
	if err := importWith(v); !errors.Is(err, publication.ErrDuplicatePractice) || calls != 2 {
		t.Fatal(err, calls)
	}
	var raw string
	if err := db.QueryRow("SELECT payload FROM outbox WHERE id<>? AND acked_at IS NULL", p.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	next, err := Parse(ctx, lex, bytes.NewBufferString(raw))
	if err != nil || next.ID == p.ID || next.Title != p.Title+" · 단어 보강" || next.Lines[0].Chunks[0].Sense == p.Lines[0].Chunks[0].Sense ||
		next.Lines[1].Uses[0].Meaning != "기차" || next.Lines[1].Uses[0].Start != 10 {
		t.Fatal(err, next)
	}
	if err := db.QueryRow("SELECT payload FROM outbox WHERE id=? AND acked_at=678", p.ID).Scan(&raw); err != nil || raw != string(src) {
		t.Fatal("original delivery changed", err)
	}
	fresh, err := database.Open(ctx, filepath.Join(t.TempDir(), "fresh.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	if err := publication.SaveEnriched(ctx, fresh, p, next); err != nil {
		t.Fatal(err)
	}
	if err := publication.Save(ctx, fresh, p); !errors.Is(err, publication.ErrDuplicatePractice) {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*lesson.Draft){
		"changed speaker":          func(d *lesson.Draft) { d.Lines[1].Mine = true },
		"changed text":             func(d *lesson.Draft) { d.Lines[1].Text = "Take the train." },
		"changed word":             func(d *lesson.Draft) { d.Lines[0].Uses[0].Meaning = "은행" },
		"changed phrase":           func(d *lesson.Draft) { d.Lines[0].Chunks[0].Meaning = "은행" },
		"missing new base meaning": func(d *lesson.Draft) { d.Lines[1].Uses[0].BaseMeaning = "" },
		"unknown sense":            func(d *lesson.Draft) { d.Lines[1].Uses[0].Sense = "unknown" },
		"no new card":              func(d *lesson.Draft) { d.Lines[1].Uses = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := lesson.FromPractice(next)
			mutate(&d)
			dst, err := database.Open(ctx, filepath.Join(t.TempDir(), "invalid.sqlite"))
			if err != nil {
				t.Fatal(err)
			}
			defer dst.Close()
			candidate, err := enrichedPractice(ctx, lex, p, d)
			if err == nil {
				err = publication.SaveEnriched(ctx, dst, p, candidate)
			}
			if err == nil {
				t.Fatal("accepted invalid enrichment")
			}
		})
	}
}

func TestSuppliedGlossSurvivesImportAndEnrichment(t *testing.T) {
	ctx, lex := t.Context(), lessontest.Lexicon(t)
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "import.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := lex.Exec(`INSERT INTO senses VALUES
 (11,'ja:send','ja','送る','send','おくる'),(12,'ja:today','ja','今日','today','きょう');
 INSERT INTO forms VALUES ('送る','おくる',11,1),('今日','きょう',12,1)`); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../../contracts/practice-study-ja.json")
	if err != nil {
		t.Fatal(err)
	}
	var p wire.Practice
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	p.Lines[0].Uses[0].BaseMeaning = ""
	raw, err = json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := Import(ctx, db, lex, bytes.NewReader(raw), nil); err != nil {
		t.Fatal(err)
	}
	draft := lesson.FromPractice(p)
	draft.Lines[0].Uses = append(draft.Lines[0].Uses, lesson.Use{Surface: "今日", Lemma: "今日", Sense: "ja:today", Meaning: "오늘", BaseMeaning: "오늘"})
	if err := Enrich(ctx, db, lex, bytes.NewReader(raw), func(context.Context, string) (string, error) {
		data, err := json.Marshal(review.Verdict{Decision: review.Correct, Reason: "add today", Draft: &draft})
		return string(data), err
	}); err != nil {
		t.Fatal(err)
	}
	for index, op := range []string{"=", "<>"} {
		var payload []byte
		if err := db.QueryRow("SELECT payload FROM outbox WHERE id"+op+"?", p.ID).Scan(&payload); err != nil {
			t.Fatal(err)
		}
		var got wire.Practice
		if err := json.Unmarshal(payload, &got); err != nil {
			t.Fatal(err)
		}
		if got.Study == nil || got.Study.Lines[0].Uses[index].BaseMeaning != "보내다" || got.Lines[0].Uses[index].BaseMeaning != "" {
			t.Fatalf("lost gloss or mutated source %s", payload)
		}
	}
}
