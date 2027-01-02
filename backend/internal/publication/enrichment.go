package publication

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

const edition = "enriched:"

func checkDuplicate(ctx context.Context, tx *sql.Tx, key string) error {
	var exists bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM practices WHERE fingerprint IN (?,?))", key, edition+key).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return ErrDuplicatePractice
	}
	return nil
}

// CheckEnrichment avoids a model call for a duplicate edition or a mismatched
// source. SaveEnriched repeats the check in the publication transaction.
func CheckEnrichment(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, original wire.Practice) error {
	// A later study supplement is independent of the imported dialogue.
	original.Study = nil
	raw, err := json.Marshal(original)
	if err != nil {
		return err
	}
	key := fingerprint(original)
	var duplicate, mismatch bool
	err = db.QueryRowContext(ctx, `SELECT
    EXISTS(SELECT 1 FROM practices WHERE fingerprint=?),
    EXISTS(SELECT 1 FROM practices p LEFT JOIN practice_documents o ON o.id=p.id
           WHERE (p.id=? OR p.fingerprint=?) AND json_remove(o.payload,'$.study') IS NOT ?)`,
		edition+key, original.ID, key, string(raw)).Scan(&duplicate, &mismatch)
	if err != nil {
		return err
	}
	if duplicate {
		return ErrDuplicatePractice
	}
	if mismatch {
		return errors.New("source differs from the published practice")
	}
	return nil
}

// SaveEnriched permits one additive edition without disturbing the original
// delivery, saved expressions or activity acknowledgments.
func SaveEnriched(ctx context.Context, db *sql.DB, original, next wire.Practice) error {
	if err := original.Validate(); err != nil {
		return err
	}
	if err := checkCards(original, next); err != nil {
		return err
	}
	next.Title = original.Title + " · 단어 보강"
	prepared, err := preparePractice(next)
	if err != nil {
		return err
	}
	prepared.fingerprint = edition + prepared.fingerprint
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := CheckEnrichment(ctx, tx, original); err != nil {
		return err
	}
	if err := insertPractice(ctx, tx, prepared); err != nil {
		return err
	}
	return tx.Commit()
}

func checkCards(p, next wire.Practice) error {
	if p.ID == next.ID || p.Lang != next.Lang || p.Version() != next.Version() || len(p.Lines) != len(next.Lines) ||
		p.Category != next.Category || p.Situation != next.Situation || !slices.Equal(p.Tags, next.Tags) {
		return errors.New("invalid enrichment source or identity")
	}
	added := false
	for i, line := range next.Lines {
		old := p.Lines[i]
		if old.Text != line.Text || old.Mine != line.Mine || old.Reading != line.Reading ||
			!slices.Equal(old.Ruby, line.Ruby) || old.Translation != line.Translation {
			return fmt.Errorf("enrichment changed dialogue on line %d", i+1)
		}
		for _, u := range old.Uses {
			if !slices.Contains(line.Uses, u) {
				return fmt.Errorf("enrichment lost word %q on line %d", u.Surface, i+1)
			}
		}
		for _, u := range line.Uses {
			if u.BaseMeaning == "" && !slices.Contains(old.Uses, u) {
				return fmt.Errorf("new word %q on line %d needs baseMeaning", u.Surface, i+1)
			}
		}
		for _, c := range old.Chunks {
			c.Sense = wire.ChunkSense(next.ID, i, c.Start, c.End)
			if !slices.Contains(line.Chunks, c) {
				return fmt.Errorf("enrichment lost chunk %q on line %d", c.Surface, i+1)
			}
		}
		added = added || len(line.Uses) > len(old.Uses) || len(line.Chunks) > len(old.Chunks)
	}
	if !added {
		return errors.New("enrichment added no lookup cards")
	}
	return nil
}
