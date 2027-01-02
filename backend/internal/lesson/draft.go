// Package lesson validates authored dialogue and projects it onto exact, selectable utterance ranges.
package lesson

import (
	"encoding/json/v2"
	"errors"
	"fmt"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// Categories returns a fresh copy in the planner's initial tie-break order.
func Categories() []string {
	return []string{
		"일상", "교통", "여행·숙박", "카페·식당", "친구·관계", "업무",
		"쇼핑", "학교·학습", "건강·진료", "취미·여가", "생활 서비스",
	}
}

// Draft is the complete learner-facing material authored by the agent.
type Draft struct {
	Tags      []string `json:"tags,omitempty"`
	Title     string   `json:"title"`
	Category  string   `json:"category"`
	Situation string   `json:"situation"`
	Lines     []Line   `json:"lines"`
}

type Line struct {
	Mine        bool    `json:"mine"`
	Text        string  `json:"text"`
	Translation string  `json:"translation"`
	Reading     string  `json:"reading,omitempty"`
	Annotated   string  `json:"annotated,omitempty"`
	Uses        []Use   `json:"uses"`
	Chunks      []Chunk `json:"chunks"`
}

type Use struct {
	Surface     string `json:"surface"`
	Lemma       string `json:"lemma"`
	Sense       string `json:"sense"`
	Meaning     string `json:"meaning"`
	BaseMeaning string `json:"baseMeaning,omitempty"`
	Start       *int   `json:"start,omitempty"`
}

type Chunk struct {
	Surface string `json:"surface"`
	Meaning string `json:"meaning"`
	Start   *int   `json:"start,omitempty"`
}

// Defect identifies the field that needs correction.
type Defect struct {
	Path string
	Err  error
}

func (e *Defect) Error() string { return e.Path + ": " + e.Err.Error() }
func (e *Defect) Unwrap() error { return e.Err }

func Invalid(path, format string, args ...any) error {
	return &Defect{Path: path, Err: fmt.Errorf(format, args...)}
}

// A missing speaker is different from the other speaker (mine=false).
func (l *Line) UnmarshalJSON(data []byte) error {
	var raw struct {
		Mine        *bool   `json:"mine"`
		Text        string  `json:"text"`
		Translation string  `json:"translation"`
		Reading     string  `json:"reading,omitempty"`
		Annotated   string  `json:"annotated,omitempty"`
		Uses        []Use   `json:"uses"`
		Chunks      []Chunk `json:"chunks"`
	}
	if err := json.Unmarshal(data, &raw, json.RejectUnknownMembers(true)); err != nil {
		return err
	}
	if raw.Mine == nil || raw.Uses == nil || raw.Chunks == nil {
		return errors.New("mine, uses and chunks must be specified")
	}
	*l = Line{*raw.Mine, raw.Text, raw.Translation, raw.Reading, raw.Annotated, raw.Uses, raw.Chunks}
	return nil
}

func (c *Draft) UnmarshalJSON(data []byte) error {
	type plain Draft
	var raw plain
	if err := json.Unmarshal(data, &raw, json.RejectUnknownMembers(true)); err != nil {
		return err
	}
	*c = Draft(raw)
	return nil
}

// FromPractice removes storage coordinates and synthetic chunk IDs from
// the review projection while keeping exact positions for repeated quotes.
func FromPractice(p wire.Practice) Draft {
	c := Draft{Tags: p.Tags, Title: p.Title, Category: p.Category, Situation: p.Situation}
	for _, line := range p.Lines {
		l := Line{Mine: line.Mine, Text: line.Text, Translation: line.Translation, Reading: line.Reading,
			Uses: []Use{}, Chunks: []Chunk{}}
		if line.Ruby != nil {
			l.Reading, l.Annotated = "", annotate(line)
		}
		for _, u := range line.Uses {
			l.Uses = append(l.Uses, Use{Surface: u.Surface, Lemma: u.Lemma, Sense: u.Sense, Meaning: u.Meaning, BaseMeaning: u.BaseMeaning, Start: new(u.Start)})
		}
		for _, chunk := range line.Chunks {
			l.Chunks = append(l.Chunks, Chunk{Surface: chunk.Surface, Meaning: chunk.Meaning, Start: new(chunk.Start)})
		}
		c.Lines = append(c.Lines, l)
	}
	return c
}
