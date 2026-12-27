package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"

	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

type confirmedSettings struct{ wire.Generation }

func (s *confirmedSettings) String() string {
	if s.UnreadLimit == 0 {
		return ""
	}
	return fmt.Sprintf("%d/%d", s.Daily, s.UnreadLimit)
}

func (s *confirmedSettings) Set(raw string) error {
	_, err := fmt.Sscanf(raw, "%d/%d", &s.Daily, &s.UnreadLimit)
	if err != nil || raw != s.String() || s.Daily < 0 || s.Daily > 10 || s.UnreadLimit < 1 || s.UnreadLimit > 100 {
		return errors.New("expected daily/unread limit (0-10 and 1-100)")
	}
	return nil
}

func printSettings(ctx context.Context, db *sql.DB, day string, out io.Writer) error {
	err := publication.GenerationReady(ctx, db, day)
	switch {
	case errors.Is(err, publication.ErrRestored), errors.Is(err, publication.ErrDeferred):
		fmt.Fprintln(out, err)
	case err != nil:
		return err
	default:
		fmt.Fprintln(out, "generation recovery: no hold")
	}
	for _, lang := range []string{"en", "ja"} {
		today, latest, changed, err := publication.Settings(ctx, db, lang, day)
		if err != nil {
			return err
		}
		if changed == "" {
			changed = "default"
		}
		fmt.Fprintf(out, "%s daily/unread limit: today=%d/%d latest=%d/%d (%s)\n",
			lang, today.Daily, today.UnreadLimit, latest.Daily, latest.UnreadLimit, changed)
	}
	return nil
}
