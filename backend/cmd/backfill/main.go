// Command backfill adds reviewed study metadata while the PC service is stopped.
package main

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"slices"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/publication"
	"github.com/miinhho/personal-language-study-app/backend/internal/relay"
	"github.com/miinhho/personal-language-study-app/backend/internal/study"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func main() {
	path := flag.String("db", "", "existing study database")
	dict := flag.String("lexicon", "", "read-only dictionary")
	input := flag.String("input", "", "reviewed Korean meanings by occurrence (JSON array)")
	flag.Parse()
	if *path == "" || *dict == "" || *input == "" || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(context.Background(), *path, *dict, *input); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, path, dict, input string) error {
	if _, err := os.Stat(path); err != nil {
		return err
	}
	data, err := os.ReadFile(input)
	if err != nil {
		return err
	}
	glosses, err := parse(data)
	if err != nil {
		return err
	}
	lex, err := database.OpenLexicon(ctx, dict)
	if err != nil {
		return err
	}
	defer lex.Close()
	db, err := database.Open(ctx, path)
	if err != nil {
		return err
	}
	defer db.Close()
	n, err := backfill(ctx, db, lex, glosses)
	if err == nil {
		fmt.Printf("Updated and queued %d practices.\n", n)
	}
	return err
}

type occurrence struct {
	id          string
	line, start int
	sense       string
}

func parse(data []byte) (map[occurrence]string, error) {
	var items []struct {
		ID          string `json:"id"`
		Line        *int   `json:"line"`
		Start       *int   `json:"start"`
		Sense       string `json:"sense"`
		BaseMeaning string `json:"baseMeaning"`
	}
	if err := json.Unmarshal(data, &items, json.RejectUnknownMembers(true)); err != nil {
		return nil, err
	}
	if items == nil {
		return nil, errors.New("expected an array of meanings")
	}
	result := make(map[occurrence]string)
	for i, item := range items {
		if item.ID == "" || item.Line == nil || item.Start == nil || item.Sense == "" || item.BaseMeaning == "" {
			return nil, fmt.Errorf("incomplete entry %d", i)
		}
		key := occurrence{item.ID, *item.Line, *item.Start, item.Sense}
		if _, ok := result[key]; ok {
			return nil, fmt.Errorf("duplicate entry %d", i)
		}
		result[key] = item.BaseMeaning
	}
	return result, nil
}

func backfill(ctx context.Context, db, lex *sql.DB, glosses map[occurrence]string) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var last string
	count := 0
	for {
		var raw []byte
		var id, lang string
		var created int64
		err := tx.QueryRowContext(ctx, `SELECT p.id,p.lang,p.created_at,d.payload FROM practices p
 LEFT JOIN practice_documents d ON d.id=p.id WHERE p.id>? ORDER BY p.id LIMIT 1`, last).Scan(&id, &lang, &created, &raw)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return 0, err
		}
		last = id
		var p wire.Practice
		if err := json.Unmarshal(raw, &p, json.RejectUnknownMembers(true)); err != nil {
			return 0, fmt.Errorf("%s: %w", id, err)
		}
		if p.ID != id || p.Lang != lang || p.CreatedAt != created {
			return 0, fmt.Errorf("%s: inconsistent original", id)
		}
		if err := p.Validate(); err != nil {
			return 0, fmt.Errorf("%s: %w", id, err)
		}
		extra, err := supplement(ctx, lex, p, glosses)
		if err != nil {
			return 0, fmt.Errorf("%s: %w", id, err)
		}
		if extra == nil {
			continue
		}
		p.Study = extra
		payload, err := publication.AttachStudy(ctx, tx, p)
		if err != nil {
			return 0, fmt.Errorf("%s: %w", id, err)
		}
		if err := relay.QueueStudy(ctx, tx, p, payload); err != nil {
			return 0, err
		}
		count++
	}
	if len(glosses) != 0 {
		return 0, fmt.Errorf("%d unmatched meanings", len(glosses))
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return count, nil
}

// Build with the supplied glosses on a copy. The original usages are
// collection identities, including their historically absent base meanings.
func supplement(ctx context.Context, lex *sql.DB, p wire.Practice, glosses map[occurrence]string) (*wire.Study, error) {
	draft := p
	draft.Lines = slices.Clone(p.Lines)
	for i, line := range p.Lines {
		draft.Lines[i].Uses = slices.Clone(line.Uses)
		for j, u := range line.Uses {
			if u.BaseMeaning != "" {
				continue
			}
			key := occurrence{p.ID, i, u.Start, u.Sense}
			gloss := glosses[key]
			if p.Study != nil {
				if gloss != "" && gloss != p.Study.Lines[i].Uses[j].BaseMeaning {
					return nil, fmt.Errorf("conflicting meaning at line %d start %d", i, u.Start)
				}
			} else if gloss == "" {
				return nil, fmt.Errorf("missing meaning at line %d start %d", i, u.Start)
			}
			draft.Lines[i].Uses[j].BaseMeaning = gloss
			delete(glosses, key)
		}
	}
	if p.Study != nil {
		return nil, nil
	}
	return study.Build(ctx, lex, draft)
}
