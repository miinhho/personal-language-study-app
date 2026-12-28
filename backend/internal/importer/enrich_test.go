package importer

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"path/filepath"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/generator/review"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
)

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
	draft.Lines[1].Uses = []lesson.Use{{Surface: "train", Lemma: "train", Sense: "train", Meaning: "기차"}}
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
		"changed speaker": func(d *lesson.Draft) { d.Lines[1].Mine = true },
		"changed text":    func(d *lesson.Draft) { d.Lines[1].Text = "Take the train." },
		"changed word":    func(d *lesson.Draft) { d.Lines[0].Uses[0].Meaning = "은행" },
		"changed phrase":  func(d *lesson.Draft) { d.Lines[0].Chunks[0].Meaning = "은행" },
		"unknown sense":   func(d *lesson.Draft) { d.Lines[1].Uses[0].Sense = "unknown" },
		"no new card":     func(d *lesson.Draft) { d.Lines[1].Uses = nil },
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
