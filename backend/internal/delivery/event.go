package delivery

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/miinhho/personal-language-study-app/backend/internal/grammar"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// ErrInvalidEvent identifies malformed records that a reconnect cannot repair.
var ErrInvalidEvent = errors.New("invalid learning event")

type eventReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// ValidateEvent checks references against immutable PC originals. Events may
// arrive out of order, so no earlier mobile activity needs to have arrived.
func ValidateEvent(ctx context.Context, db eventReader, e wire.Event) error {
	if err := e.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidEvent, err)
	}
	var line int
	switch {
	case e.Progress != nil:
		line = e.Progress.Line
	case e.Source != nil:
		line = e.Source.Line
	default:
		return nil
	}
	var original, translation string
	lesson, err := grammar.Lookup(e.PracticeID)
	if err != nil {
		return err
	}
	if lesson.ID != "" {
		if e.Source == nil || e.Lang != lesson.Lang || line >= len(lesson.Lines) {
			return fmt.Errorf("%w: invalid textbook reference", ErrInvalidEvent)
		}
		example := lesson.Lines[line]
		if slices.Contains(example.Uses, e.Source.Usage) || slices.Contains(example.Chunks, e.Source.Usage) {
			return nil
		}
		original, translation = example.Text, example.Translation
	} else {
		err = db.QueryRowContext(ctx, `SELECT u.original, u.translation FROM utterances u
		JOIN practices p ON p.id=u.practice
		WHERE p.id=? AND p.lang=? AND u.line=?`, e.PracticeID, e.Lang, line).Scan(&original, &translation)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: unknown practice line", ErrInvalidEvent)
		}
		if err != nil {
			return fmt.Errorf("find practice line: %w", err)
		}
	}
	units := utf16.Encode([]rune(original))
	if e.Progress != nil {
		offset := e.Progress.Offset
		if offset < 0 || offset > len(units) || (offset < len(units) && units[offset] >= 0xdc00 && units[offset] <= 0xdfff) {
			return fmt.Errorf("%w: invalid UTF-16 playback position", ErrInvalidEvent)
		}
		return nil
	}
	u := e.Source.Usage
	if !u.Matches(units) {
		return fmt.Errorf("%w: selection does not match original", ErrInvalidEvent)
	}
	if u.Sense == fmt.Sprintf("manual:%s:%d:%d:%d", e.PracticeID, line, u.Start, u.End) &&
		u.Lemma == u.Surface && u.Meaning == translation && u.BaseMeaning == "" {
		return nil
	}
	if lesson.ID != "" {
		return fmt.Errorf("%w: unknown textbook usage", ErrInvalidEvent)
	}
	if strings.HasPrefix(u.Sense, "chunk:") {
		if u.BaseMeaning != "" {
			return fmt.Errorf("%w: unexpected chunk gloss", ErrInvalidEvent)
		}
		var found int
		err := db.QueryRowContext(ctx, `SELECT 1 FROM chunks WHERE practice=? AND line=?
            AND start_unit=? AND end_unit=? AND surface=? AND lemma=? AND sense=? AND meaning=?`,
			e.PracticeID, line, u.Start, u.End, u.Surface, u.Lemma, u.Sense, u.Meaning).Scan(&found)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: unknown chunk", ErrInvalidEvent)
		}
		return err
	}
	var found int
	err = db.QueryRowContext(ctx, `SELECT 1 FROM usages
		WHERE practice=? AND line=? AND start_unit=? AND end_unit=? AND lemma=? AND sense=? AND meaning=?
        AND (SELECT coalesce(json_extract(entry.value,'$.baseMeaning'),'')
            FROM practice_documents o, json_each(o.payload,'$.lines[' || usages.line || '].uses') entry
            WHERE o.id=usages.practice AND json_extract(entry.value,'$.start')=usages.start_unit)=?`,
		e.PracticeID, line, u.Start, u.End, u.Lemma, u.Sense, u.Meaning, u.BaseMeaning).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: unknown usage", ErrInvalidEvent)
	}
	if err != nil {
		return fmt.Errorf("find original usage: %w", err)
	}
	return nil
}
