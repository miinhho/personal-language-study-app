// Package generator prepares grounded prompts and verifies model output locally.
package generator

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json/jsontext"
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

func validCategory(category string) bool {
	if category != strings.TrimSpace(category) || !contains(category, unicode.Hangul) {
		return false
	}
	for _, r := range category {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(" ·&/-", r) {
			return false
		}
	}
	return true
}

func kanaReading(reading string) bool {
	kana := false
	for _, r := range reading {
		switch {
		case unicode.In(r, unicode.Hiragana, unicode.Katakana):
			kana = true
		case unicode.IsPunct(r), unicode.IsSpace(r), strings.ContainsRune("ーｰﾞﾟ\u3099\u309a〜～", r):
		default:
			return false
		}
	}
	return kana
}

// Parse accepts one practice. ACP supplies content only, while offline imports
// may already have a stable ID and creation time.
func Parse(ctx context.Context, lexicon *sql.DB, src io.Reader, requested string) (wire.Practice, error) {
	return parse(ctx, lexicon, src, requested, false)
}

func parse(ctx context.Context, lexicon *sql.DB, src io.Reader, requested string, inferOffsets bool) (wire.Practice, error) {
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
	if requested != "" && !validCategory(p.Category) {
		return p, errors.New("generated practice requires a Korean category label")
	}
	if requested != "" || p.ID == "" {
		p.ID = rand.Text()
	}
	if requested != "" || p.CreatedAt == 0 {
		p.CreatedAt = time.Now().UnixMilli()
	}
	// False and zero are valid values, so distinguish missing fields from their
	// decoded defaults. Only ACP drafts may omit both offsets.
	var required struct {
		Lines []struct {
			Mine *bool `json:"mine"`
			Uses []struct {
				Start jsontext.Value `json:"start"`
				End   jsontext.Value `json:"end"`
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
		for j, u := range l.Uses {
			offsets := required.Lines[i].Uses[j]
			switch {
			case offsets.Start == nil && offsets.End == nil && inferOffsets:
				start, end, err := uniqueSurfaceRange(l.Text, u.Surface)
				if err != nil {
					return p, fmt.Errorf("line %d use %d: %w", i, j, err)
				}
				p.Lines[i].Uses[j].Start, p.Lines[i].Uses[j].End = start, end
			case offsets.Start == nil || offsets.End == nil:
				return p, fmt.Errorf("line %d: specify both offsets for %q", i, u.Surface)
			case bytes.Equal(bytes.TrimSpace(offsets.Start), []byte("null")) || bytes.Equal(bytes.TrimSpace(offsets.End), []byte("null")):
				return p, fmt.Errorf("line %d: offsets cannot be null", i)
			}
		}
	}
	if err := p.Validate(); err != nil {
		return p, err
	}
	if len(p.Lines) > 20 || !contains(p.Title, unicode.Hangul) {
		return p, errors.New("expected a Korean title and at most 20 lines")
	}
	for i, l := range p.Lines {
		if !contains(l.Translation, unicode.Hangul) || (p.Lang == "en" && !contains(l.Text, unicode.Latin)) ||
			(p.Lang == "ja" && (!contains(l.Text, unicode.Hiragana, unicode.Katakana, unicode.Han) ||
				!kanaReading(l.Reading))) {
			return p, fmt.Errorf("line %d: check original, Korean translation and Japanese reading", i)
		}
		for _, u := range l.Uses {
			if p.Lang == "en" && !englishUsageBoundary(l.Text, u.Start, u.End) {
				return p, fmt.Errorf("line %d: expression %q cuts through an English word", i, u.Surface)
			}
			if !contains(u.Meaning, unicode.Hangul) {
				return p, fmt.Errorf("line %d: Korean meaning required", i)
			}
			valid, err := database.ValidSurface(ctx, lexicon, p.Lang, u.Sense, u.Lemma, u.Surface)
			if err != nil {
				return p, fmt.Errorf("line %d: sense %q: %w", i, u.Sense, err)
			}
			if !valid {
				return p, fmt.Errorf("line %d: dictionary cannot verify %q as %q for sense %q", i, u.Surface, u.Lemma, u.Sense)
			}
		}
	}
	return p, nil
}

type Generate func(ctx context.Context, prompt string) (string, error)

// Refill limits the run to the initial shortage. Each group has one generation
// turn and one independent quality review. A rejection stops further requests.
func Refill(ctx context.Context, db, lexicon *sql.DB, lang string, target, batch int, generate Generate) (err error) {
	if (lang != "en" && lang != "ja") || target < 1 || target > 50 || batch < 1 || batch > 5 {
		return errors.New("expected en or ja, target 1-50 and batch 1-5")
	}
	stock, err := database.Unread(ctx, db, lang)
	if err != nil || stock >= target {
		return err
	}
	owner := rand.Text()
	defer func() { err = errors.Join(err, database.ReleaseGeneration(ctx, db, lang, owner)) }()
	for left := target - stock; left > 0; {
		needed, err := database.ReserveGeneration(ctx, db, lang, owner, target)
		if err != nil || !needed {
			return err
		}
		plan, err := makePlan(ctx, db, lexicon, lang, time.Now().UnixMilli())
		if err != nil {
			return err
		}
		n := min(batch, left)
		if plan.Target != nil {
			n = 1
		}
		prompt, err := plan.prompt(lang, n)
		if err != nil {
			return err
		}
		data, err := generate(ctx, prompt)
		if err != nil {
			return err
		}
		accepted, rejected := reviewGroup(ctx, lexicon, lang, plan, n, data, generate)
		if len(accepted) > 0 {
			if err := database.SaveGeneratedBatch(ctx, db, accepted, owner, target); err != nil {
				return err
			}
		}
		if rejected != nil {
			return rejected
		}
		left -= n
	}
	return nil
}

func reviewGroup(ctx context.Context, lex *sql.DB, lang string, request plan, n int, raw string, generate Generate) ([]wire.Practice, error) {
	items := []jsontext.Value{[]byte(raw)}
	if n > 1 {
		if err := json.Unmarshal([]byte(raw), &items); err != nil {
			return nil, fmt.Errorf("decode draft group: %w", err)
		}
		if len(items) != n {
			return nil, fmt.Errorf("expected %d drafts, got %d", n, len(items))
		}
	}
	var drafts []wire.Practice
	var rejected error
	seen := make(map[string]bool)
	allowed := make(map[string]bool)
	for _, label := range request.labels(n) {
		allowed[label] = true
	}
	for i, item := range items {
		p, err := ParseDraft(ctx, lex, string(item), lang)
		if err == nil {
			err = request.validate(p)
		}
		key := situationKey(p.Situation)
		if err == nil && seen[key] {
			err = errors.New("repeated situation in group")
		}
		if err == nil && !allowed[p.Category] {
			err = fmt.Errorf("unrequested or repeated category %q", p.Category)
		}
		if err != nil {
			rejected = errors.Join(rejected, fmt.Errorf("draft %d: %w", i, err))
			continue
		}
		seen[key] = true
		delete(allowed, p.Category)
		drafts = append(drafts, p)
	}
	if len(drafts) == 0 {
		return nil, rejected
	}
	var previous []string
	if request.Target != nil {
		previous = request.Target.Previous
	}
	prompt, err := ReviewPrompt(ctx, lex, drafts, previous...)
	if err != nil {
		return nil, err
	}
	report, err := generate(ctx, prompt)
	if err != nil {
		return nil, err
	}
	reasons, err := CheckReview(report, len(drafts))
	if err != nil {
		return nil, err
	}
	var accepted []wire.Practice
	for i, reason := range reasons {
		if reason != "" {
			rejected = errors.Join(rejected, fmt.Errorf("review %q: %s", drafts[i].Title, reason))
			continue
		}
		accepted = append(accepted, drafts[i])
	}
	return accepted, rejected
}
