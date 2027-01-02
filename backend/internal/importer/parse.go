package importer

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json/v2"
	"fmt"
	"io"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// Parse imports a complete wire practice. Explicit IDs, timestamps and
// UTF-16 offsets are preserved. A new document gets its own chunk IDs.
func Parse(ctx context.Context, lex *sql.DB, src io.Reader) (wire.Practice, error) {
	var p wire.Practice
	const maxBytes = 500_000
	data, err := io.ReadAll(io.LimitReader(src, maxBytes+1))
	if err != nil {
		return p, err
	}
	if len(data) > maxBytes {
		return p, lesson.Invalid("practice", "input exceeds 500 KB")
	}
	type importUsage struct {
		Start       *int   `json:"start"`
		End         *int   `json:"end"`
		Surface     string `json:"surface"`
		Lemma       string `json:"lemma"`
		Sense       string `json:"sense"`
		Meaning     string `json:"meaning"`
		BaseMeaning string `json:"baseMeaning,omitempty"`
	}
	type importLine struct {
		Mine        *bool         `json:"mine"`
		Text        string        `json:"text"`
		Translation string        `json:"translation"`
		Reading     string        `json:"reading"`
		Ruby        wire.Rubies   `json:"ruby"`
		Uses        []importUsage `json:"uses"`
		Chunks      []importUsage `json:"chunks"`
	}
	var raw struct {
		Study     *wire.Study  `json:"study"`
		ID        string       `json:"id"`
		Lang      string       `json:"lang"`
		Title     string       `json:"title"`
		Category  string       `json:"category"`
		Situation string       `json:"situation"`
		CreatedAt int64        `json:"createdAt"`
		Lines     []importLine `json:"lines"`
		Tags      []string     `json:"tags"`
	}
	if err := json.Unmarshal(data, &raw, json.RejectUnknownMembers(true)); err != nil {
		return p, &lesson.Defect{Path: "practice", Err: err}
	}
	p = wire.Practice{Study: raw.Study, ID: raw.ID, Lang: raw.Lang, Title: raw.Title, Category: raw.Category,
		Situation: raw.Situation, CreatedAt: raw.CreatedAt, Tags: raw.Tags}
	if p.ID == "" {
		p.ID = rand.Text()
	}
	if p.CreatedAt == 0 {
		p.CreatedAt = time.Now().UnixMilli()
	}
	if p.Lang != "en" && p.Lang != "ja" {
		return p, lesson.Invalid("lang", "expected en or ja")
	}
	if !lesson.Korean(p.Title) {
		return p, lesson.Invalid("title", "provide a Korean title")
	}
	if len(raw.Lines) < 2 || len(raw.Lines) > 20 {
		return p, lesson.Invalid("lines", "invalid number of lines")
	}
	for i, l := range raw.Lines {
		path := fmt.Sprintf("lines[%d]", i)
		if l.Mine == nil || l.Uses == nil {
			return p, lesson.Invalid(path, "specify mine and uses")
		}
		if !lesson.Korean(l.Translation) {
			return p, lesson.Invalid(path+".translation", "provide a Korean translation")
		}
		line := wire.Line{Mine: *l.Mine, Text: l.Text, Translation: l.Translation,
			Reading: l.Reading, Ruby: l.Ruby, Uses: []wire.Usage{}}
		convert := func(u importUsage, path string, dictionary bool) (wire.Usage, error) {
			if u.Start == nil || u.End == nil {
				return wire.Usage{}, lesson.Invalid(path, "specify both UTF-16 start and end")
			}
			start, end, err := lesson.CardRange(p.Lang, l.Text, u.Surface, u.Start)
			if err != nil || end != *u.End {
				return wire.Usage{}, lesson.Invalid(path, "range must match the exact UTF-16 quote")
			}
			use := wire.Usage{Start: start, End: end, Surface: u.Surface, Lemma: u.Lemma, Sense: u.Sense, Meaning: u.Meaning, BaseMeaning: u.BaseMeaning}
			if dictionary {
				if err := lesson.CheckDictionary(ctx, lex, p.Lang, path, use); err != nil {
					return wire.Usage{}, err
				}
			} else if !lesson.Korean(use.Meaning) {
				return wire.Usage{}, lesson.Invalid(path, "provide a Korean contextual meaning")
			}
			return use, nil
		}
		for j, u := range l.Uses {
			use, err := convert(u, fmt.Sprintf("%s.uses[%d]", path, j), true)
			if err != nil {
				return p, err
			}
			line.Uses = append(line.Uses, use)
		}
		for j, u := range l.Chunks {
			chunk, err := convert(u, fmt.Sprintf("%s.chunks[%d]", path, j), false)
			if err != nil {
				return p, err
			}
			if chunk.Sense == "" {
				chunk.Sense = wire.ChunkSense(p.ID, i, chunk.Start, chunk.End)
			} else if raw.ID == "" {
				return p, lesson.Invalid(fmt.Sprintf("%s.chunks[%d].sense", path, j), "omit the chunk sense when the practice has no id")
			}
			line.Chunks = append(line.Chunks, chunk)
		}
		p.Lines = append(p.Lines, line)
	}
	if err := p.Validate(); err != nil {
		return p, &lesson.Defect{Path: "practice", Err: err}
	}
	if p.Lang == "ja" {
		for i, line := range p.Lines {
			path := fmt.Sprintf("lines[%d].reading", i)
			var err error
			if line.Ruby == nil {
				if !lesson.Kana(line.Reading) {
					return p, lesson.Invalid(path, "provide a Japanese kana reading")
				}
				err = lesson.CheckReading(ctx, lex, path, line.Text, line.Reading)
			} else {
				err = lesson.CheckAlignedReading(ctx, lex, path, line)
			}
			if err != nil {
				return p, err
			}
		}
	}
	return p, nil
}
