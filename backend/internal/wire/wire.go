// Package wire defines the immutable v1 transfer records.
package wire

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

const Version = 1

type Practice struct {
	ID        string   `json:"id"`
	Lang      string   `json:"lang"`
	Title     string   `json:"title"`
	Category  string   `json:"category"`
	Situation string   `json:"situation"`
	CreatedAt int64    `json:"createdAt"`
	Lines     []Line   `json:"lines"`
	Tags      []string `json:"tags,omitempty"`
}

type Line struct {
	Mine        bool    `json:"mine"`
	Text        string  `json:"text"`
	Translation string  `json:"translation"`
	Uses        []Usage `json:"uses"`
	Reading     string  `json:"reading,omitempty"`
}

type Usage struct {
	Start   int    `json:"start"`
	End     int    `json:"end"`
	Surface string `json:"surface"`
	Lemma   string `json:"lemma"`
	Sense   string `json:"sense"`
	Meaning string `json:"meaning"`
}

type Source struct {
	PracticeID string `json:"practiceId"`
	Line       int    `json:"line"`
	Usage      Usage  `json:"usage"`
}

type Progress struct {
	PracticeID string `json:"practiceId"`
	FirstAt    *int64 `json:"firstAt,omitempty"`
	LastAt     *int64 `json:"lastAt,omitempty"`
	Line       int    `json:"line"`
	Offset     int    `json:"offset"`
	SavedAt    *int64 `json:"savedAt,omitempty"`
}

type Folder struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	WordIDs []string `json:"wordIds"`
}

type Memory struct {
	WordID     string  `json:"wordId"`
	Direction  string  `json:"direction"`
	Stability  float64 `json:"stability"`
	Difficulty float64 `json:"difficulty"`
	LastReview *int64  `json:"lastReview,omitempty"`
	Due        int64   `json:"due"`
	Rating     int     `json:"rating"`
	Algorithm  string  `json:"algorithm"`
	Parameters string  `json:"parameters"`
}

type Event struct {
	ID         string    `json:"id"`
	Lang       string    `json:"lang"`
	Kind       string    `json:"kind"`
	At         int64     `json:"at"`
	Day        string    `json:"day"`
	PracticeID string    `json:"practiceId,omitempty"`
	WordID     string    `json:"wordId,omitempty"`
	Source     *Source   `json:"source,omitempty"`
	Progress   *Progress `json:"progress,omitempty"`
	Folder     *Folder   `json:"folder,omitempty"`
	Memory     *Memory   `json:"memory,omitempty"`
	Rating     int       `json:"rating,omitempty"`
	Direction  string    `json:"direction,omitempty"`
	Algorithm  string    `json:"algorithm,omitempty"`
	Parameters string    `json:"parameters,omitempty"`
}

var idPattern = regexp.MustCompile("^[A-Za-z0-9_-]{1,128}$")

func validLanguage(s string) bool { return s == "en" || s == "ja" }

func filled(fields ...string) bool {
	for _, v := range fields {
		if strings.TrimSpace(v) == "" || !utf8.ValidString(v) {
			return false
		}
	}
	return true
}

func (u Usage) valid() bool {
	return u.Start >= 0 && u.End > u.Start && u.End-u.Start == len(utf16.Encode([]rune(u.Surface))) && filled(u.Surface, u.Lemma, u.Sense, u.Meaning)
}

func (p Practice) Validate() error {
	if !idPattern.MatchString(p.ID) || !validLanguage(p.Lang) || !filled(p.Title, p.Category, p.Situation) || p.CreatedAt <= 0 || len(p.Lines) < 2 || !filled(p.Tags...) {
		return errors.New("invalid practice metadata")
	}
	var mine, other, used bool
	for i, l := range p.Lines {
		if !filled(l.Text, l.Translation) || l.Uses == nil {
			return fmt.Errorf("line %d: missing original, translation or uses", i)
		}
		mine = mine || l.Mine
		other = other || !l.Mine
		units := utf16.Encode([]rune(l.Text))
		cursor := 0
		for _, u := range l.Uses {
			if !u.valid() || u.Start < cursor || u.End > len(units) || utf16.IsSurrogate(rune(units[u.Start])) && units[u.Start] >= 0xdc00 || units[u.End-1] >= 0xd800 && units[u.End-1] < 0xdc00 || string(utf16.Decode(units[u.Start:u.End])) != u.Surface {
				return fmt.Errorf("line %d: incorrect or overlapping UTF-16 range [%d,%d)", i, u.Start, u.End)
			}
			cursor = u.End
			used = true
		}
	}
	if !mine || !other || !used {
		return errors.New("both speakers and at least one expression required")
	}
	return nil
}

func (e Event) Validate() error {
	_, err := time.Parse(time.DateOnly, e.Day)
	if err != nil || !idPattern.MatchString(e.ID) || !validLanguage(e.Lang) || e.At <= 0 {
		return errors.New("invalid event metadata")
	}
	practice := idPattern.MatchString(e.PracticeID)
	memory := e.Memory != nil && filled(e.WordID) && e.Memory.WordID == e.WordID
	switch e.Kind {
	case "open", "position", "bookmark", "repeat", "play":
		if practice && e.Progress != nil && e.Progress.PracticeID == e.PracticeID && e.Progress.Line >= 0 && e.Progress.Offset >= 0 {
			return nil
		}
	case "lookup", "collect":
		if practice && e.Source != nil && e.Source.PracticeID == e.PracticeID && e.Source.Line >= 0 && e.Source.Usage.valid() && (e.Kind == "lookup" || memory) {
			return nil
		}
	case "folder", "deleteFolder":
		if e.Folder != nil && filled(e.Folder.ID, e.Folder.Name) && e.Folder.WordIDs != nil {
			return nil
		}
	case "grade":
		if memory && e.Rating >= 1 && e.Rating <= 4 && e.Memory.Rating == e.Rating && filled(e.Direction, e.Algorithm, e.Parameters) && e.Memory.Direction == e.Direction && e.Memory.Algorithm == e.Algorithm && e.Memory.Parameters == e.Parameters && e.Memory.LastReview != nil && *e.Memory.LastReview == e.At {
			return nil
		}
	}
	return fmt.Errorf("invalid %q event", e.Kind)
}
