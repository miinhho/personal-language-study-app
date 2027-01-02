package study

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/miinhho/personal-language-study-app/backend/internal/lexicon"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// Build reads a validated source, including any legacy glosses supplied by
// the caller. It never mutates a usage or fills missing Korean with English.
func Build(ctx context.Context, db *sql.DB, p wire.Practice) (*wire.Study, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	result := &wire.Study{}
	for i, l := range p.Lines {
		pieces, err := sentence(p.Lang, l)
		if err != nil {
			return nil, err
		}
		row := wire.StudyLine{Pieces: pieces, Glyphs: wire.LineGlyphs(p.Lang, l.Text)}
		var supplied []wire.StudyItem
		if p.Study != nil {
			supplied = p.Study.Lines[i].Uses
		}
		for _, group := range []struct {
			cards []wire.Usage
			out   *[]wire.StudyItem
		}{{l.Uses, &row.Uses}, {l.Chunks, &row.Chunks}} {
			for j, u := range group.cards {
				item := wire.StudyItem{Start: u.Start, End: u.End, Sense: u.Sense, BaseMeaning: u.BaseMeaning, Glyphs: wire.CardGlyphs(p.Lang, u)}
				dictionary := !strings.HasPrefix(u.Sense, "chunk:")
				if dictionary && supplied != nil {
					item.BaseMeaning = supplied[j].BaseMeaning
				}
				if dictionary && item.BaseMeaning == "" {
					// A legacy import or approved checkpoint can predate base meanings.
					// Keep it eligible for a single complete backfill.
					return nil, nil
				}
				if p.Lang == "ja" {
					item.Reading = l.ReadingFor(u)
					if db != nil && dictionary {
						r, err := lexicon.LemmaReading(ctx, db, u.Lemma, u.Sense)
						if err != nil {
							return nil, fmt.Errorf("line %d: %w", i+1, err)
						}
						item.LemmaReading = r
					}
					if item.LemmaReading == "" && u.Lemma == u.Surface {
						item.LemmaReading = item.Reading
					}
				}
				*group.out = append(*group.out, item)
			}
		}
		result.Lines = append(result.Lines, row)
	}
	return result, nil
}
