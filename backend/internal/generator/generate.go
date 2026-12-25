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
	// False and zero are valid values. A missing speaker or start offset
	// otherwise looks identical to an explicit false or zero after decoding.
	var required struct {
		Lines []struct {
			Mine *bool `json:"mine"`
			Uses []struct {
				Start *int `json:"start"`
			} `json:"uses"`
		} `json:"lines"`
	}
	if err := json.Unmarshal(data, &required); err != nil {
		return p, err
	}
	for i, l := range p.Lines {
		if required.Lines[i].Mine == nil {
			return p, fmt.Errorf("line %d: specify mine", i)
		}
		if !contains(l.Translation, unicode.Hangul) || (p.Lang == "en" && !contains(l.Text, unicode.Latin)) ||
			(p.Lang == "ja" && (!contains(l.Text, unicode.Hiragana, unicode.Katakana, unicode.Han) ||
				!contains(l.Reading, unicode.Hiragana, unicode.Katakana) || contains(l.Reading, unicode.Han, unicode.Hangul))) {
			return p, fmt.Errorf("line %d: check original, Korean translation and Japanese reading", i)
		}
		for j, u := range l.Uses {
			if required.Lines[i].Uses[j].Start == nil {
				return p, fmt.Errorf("line %d: specify start for %q", i, u.Surface)
			}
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
func Refill(ctx context.Context, db, lexicon *sql.DB, lang string, target int, generate Generate) (err error) {
	if (lang != "en" && lang != "ja") || target < 1 || target > 50 {
		return errors.New("expected en or ja and target 1-50")
	}
	stock, err := database.Unread(ctx, db, lang)
	if err != nil || stock >= target {
		return err
	}
	owner := rand.Text()
	defer func() {
		// SaveGenerated consumes the reservation on success. Cancellation or
		// validation failure should also allow an immediate retry.
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, releaseErr := db.ExecContext(cleanup, "DELETE FROM refill_leases WHERE lang=? AND owner=?", lang, owner); releaseErr != nil {
			err = errors.Join(err, releaseErr)
		}
	}()
	for i := stock; i < target; i++ {
		// Reserve only one model call. Never hold a database transaction
		// during generation. The ACP adapter times out after three minutes.
		now := time.Now()
		res, err := db.ExecContext(ctx, `INSERT INTO refill_leases(lang,owner,expires_at) VALUES(?,?,?)
            ON CONFLICT(lang) DO UPDATE SET owner=excluded.owner,expires_at=excluded.expires_at
            WHERE refill_leases.expires_at <= ?`, lang, owner, now.Add(5*time.Minute).UnixMilli(), now.UnixMilli())
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("refill already in progress for %s", lang)
		}
		// The stock may have changed between reading it and acquiring the slot.
		if current, err := database.Unread(ctx, db, lang); err != nil || current >= target {
			return err
		}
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
		if err := database.SaveGenerated(ctx, db, p, owner, target); err != nil {
			return err
		}
	}
	return nil
}
