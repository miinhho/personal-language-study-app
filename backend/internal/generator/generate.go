// Package generator prepares grounded prompts and verifies model output locally.
package generator

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func contains(text string, scripts ...*unicode.RangeTable) bool {
	return strings.ContainsFunc(text, func(r rune) bool { return unicode.In(r, scripts...) })
}

// Parse accepts one practice. ACP supplies content only, while offline imports
// may already have a stable ID and creation time.
func Parse(ctx context.Context, lexicon *sql.DB, src io.Reader, requested string) (wire.Practice, error) {
	var p wire.Practice
	const maxBytes = 500_000
	data, err := io.ReadAll(io.LimitReader(src, maxBytes+1))
	if err != nil {
		return p, err
	}
	if len(data) > maxBytes {
		return p, errors.New("practice exceeds 500 KB")
	}
	if err := json.Unmarshal(data, &p, json.RejectUnknownMembers(true)); err != nil {
		return p, err
	}
	if requested != "" && requested != p.Lang {
		return p, errors.New("wrong requested language")
	}
	if requested != "" && (len(p.Lines) < 4 || len(p.Lines) > 8 || !contains(p.Situation, unicode.Hangul)) {
		return p, errors.New("generated practice requires 4-8 lines and a Korean situation")
	}
	if requested != "" || p.ID == "" {
		p.ID = rand.Text()
	}
	if requested != "" || p.CreatedAt == 0 {
		p.CreatedAt = time.Now().UnixMilli()
	}
	if err := p.Validate(); err != nil {
		return p, err
	}
	if _, ok := situations[p.Category]; !ok || len(p.Lines) > 20 || !contains(p.Title, unicode.Hangul) {
		return p, errors.New("expected a known category, Korean title and at most 20 lines")
	}
	for i, l := range p.Lines {
		if !contains(l.Translation, unicode.Hangul) || (p.Lang == "en" && !contains(l.Text, unicode.Latin)) ||
			(p.Lang == "ja" && (!contains(l.Text, unicode.Hiragana, unicode.Katakana, unicode.Han) || !contains(l.Reading, unicode.Hiragana, unicode.Katakana))) {
			return p, fmt.Errorf("line %d: check original, Korean translation and Japanese reading", i)
		}
		for _, u := range l.Uses {
			if !contains(u.Meaning, unicode.Hangul) {
				return p, fmt.Errorf("line %d: Korean meaning required", i)
			}
			var lemma string
			err := lexicon.QueryRowContext(ctx, "SELECT lemma FROM senses WHERE id=? AND lang=?", u.Sense, p.Lang).Scan(&lemma)
			if err != nil {
				return p, fmt.Errorf("line %d: sense %q: %w", i, u.Sense, err)
			}
			if lemma != u.Lemma {
				return p, fmt.Errorf("line %d: unexpected dictionary lemma for %q", i, u.Sense)
			}
		}
	}
	return p, nil
}

type Generate func(ctx context.Context, prompt string) (string, error)

// Refill makes at most one request per missing item. A failed generation stops
// this pass, so repeated invalid responses cannot cause unbounded model calls.
func Refill(ctx context.Context, db, lexicon *sql.DB, lang string, target int, generate Generate) error {
	stock, err := database.Unread(ctx, db, lang)
	if err != nil {
		return err
	}
	for i := stock; i < target; i++ {
		prompt, err := buildPrompt(ctx, db, lang, time.Now().UnixMilli())
		if err != nil {
			return err
		}
		data, err := generate(ctx, prompt)
		if err != nil {
			return err
		}
		p, err := Parse(ctx, lexicon, strings.NewReader(data), lang)
		if err != nil {
			return fmt.Errorf("validate generated practice: %w", err)
		}
		if err := database.Save(ctx, db, p); err != nil {
			return err
		}
	}
	return nil
}
