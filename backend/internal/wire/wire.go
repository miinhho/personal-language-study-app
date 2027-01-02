// Package wire defines immutable practice and event transfer records.
package wire

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

const Version = 1

type Practice struct {
	Study     *Study   `json:"study,omitempty"`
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
	Chunks      []Usage `json:"chunks,omitempty"`
	Reading     string  `json:"reading,omitempty"`
	Ruby        Rubies  `json:"ruby,omitzero"`
}

type Usage struct {
	Start       int    `json:"start"`
	End         int    `json:"end"`
	Surface     string `json:"surface"`
	Lemma       string `json:"lemma"`
	Sense       string `json:"sense"`
	Meaning     string `json:"meaning"`
	BaseMeaning string `json:"baseMeaning,omitempty"`
}

// ChunkSense identifies a contextual selection within an immutable practice.
func ChunkSense(practiceID string, line, start, end int) string {
	return fmt.Sprintf("chunk:%s:%d:%d:%d", practiceID, line, start, end)
}

type Source struct {
	PracticeID string `json:"practiceId"`
	Line       int    `json:"line"`
	Usage      Usage  `json:"usage"`
}

type Progress struct {
	PracticeID  string `json:"practiceId"`
	FirstAt     *int64 `json:"firstAt,omitempty"`
	LastAt      *int64 `json:"lastAt,omitempty"`
	CompletedAt *int64 `json:"completedAt,omitempty"`
	Line        int    `json:"line"`
	Offset      int    `json:"offset"`
	SavedAt     *int64 `json:"savedAt,omitempty"`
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
	Phase      *string `json:"phase,omitzero"`
}

// Generation is the daily production setting recorded by the mobile client.
// Its effective date is the day after the event's local change date.
type Generation struct {
	Daily       int `json:"daily"`
	UnreadLimit int `json:"unreadLimit"`
}

type Kanji struct {
	Glyph   string `json:"glyph"`
	Meaning string `json:"meaning"`
}

type Event struct {
	Kanji      *Kanji      `json:"kanji,omitempty"`
	ID         string      `json:"id"`
	Stream     *string     `json:"stream,omitzero"`
	Sequence   *int64      `json:"sequence,omitzero"`
	Lang       string      `json:"lang"`
	Kind       string      `json:"kind"`
	At         int64       `json:"at"`
	Day        string      `json:"day"`
	PracticeID string      `json:"practiceId,omitempty"`
	WordID     string      `json:"wordId,omitempty"`
	Source     *Source     `json:"source,omitempty"`
	Progress   *Progress   `json:"progress,omitempty"`
	Folder     *Folder     `json:"folder,omitempty"`
	FolderID   string      `json:"folderId,omitempty"`
	Memory     *Memory     `json:"memory,omitempty"`
	Generation *Generation `json:"generation,omitempty"`
	Rating     int         `json:"rating,omitzero"`
	Direction  string      `json:"direction,omitempty"`
	Algorithm  string      `json:"algorithm,omitempty"`
	Parameters string      `json:"parameters,omitempty"`
}

var idPattern = regexp.MustCompile("^[A-Za-z0-9_-]{1,128}$")
var streamPattern = regexp.MustCompile("^[0-9a-f]{32}$")
var reservedID = regexp.MustCompile("^__.*__$")

func validDocumentID(id string) bool {
	return idPattern.MatchString(id) && !reservedID.MatchString(id)
}

func validLanguage(s string) bool { return s == "en" || s == "ja" }

func filled(fields ...string) bool {
	for _, v := range fields {
		if strings.TrimSpace(v) == "" || !utf8.ValidString(v) {
			return false
		}
	}
	return true
}

func unique(fields []string) bool {
	seen := make(map[string]bool, len(fields))
	for _, field := range fields {
		if seen[field] {
			return false
		}
		seen[field] = true
	}
	return true
}

func (u Usage) valid() bool {
	return u.Start >= 0 && u.End > u.Start && filled(u.Surface, u.Lemma, u.Sense, u.Meaning) &&
		u.End-u.Start == len(utf16.Encode([]rune(u.Surface)))
}

// Matches compares UTF-16 units directly so neither half of a surrogate pair
// can accidentally match a replacement character.
func (u Usage) Matches(units []uint16) bool {
	return u.Start >= 0 && u.End > u.Start && u.End <= len(units) &&
		slices.Equal(units[u.Start:u.End], utf16.Encode([]rune(u.Surface)))
}

func (p Practice) Validate() error {
	if !validDocumentID(p.ID) || !validLanguage(p.Lang) || !filled(p.Title, p.Category, p.Situation) ||
		p.CreatedAt <= 0 || len(p.Lines) < 2 || !filled(p.Tags...) || !unique(p.Tags) {
		return errors.New("invalid practice metadata")
	}
	var mine, other, used bool
	aligned := p.Version() == AlignedVersion
	for i, l := range p.Lines {
		if !filled(l.Text, l.Translation) || l.Uses == nil {
			return fmt.Errorf("line %d: missing original, translation or uses", i+1)
		}
		if aligned {
			if p.Lang != "ja" || l.Ruby == nil {
				return fmt.Errorf("line %d: aligned Japanese requires ruby on every line", i+1)
			}
			reading, err := l.AlignedReading()
			if err != nil {
				return fmt.Errorf("line %d: %w", i+1, err)
			}
			if reading != l.Reading {
				return fmt.Errorf("line %d: reading disagrees with ruby", i+1)
			}
		}
		mine = mine || l.Mine
		other = other || !l.Mine
		units := utf16.Encode([]rune(l.Text))
		cursor := 0
		for _, u := range l.Uses {
			if u.BaseMeaning != "" && (!filled(u.BaseMeaning) || !strings.ContainsFunc(u.BaseMeaning, func(r rune) bool { return unicode.Is(unicode.Hangul, r) })) {
				return fmt.Errorf("line %d: invalid Korean base meaning", i+1)
			}
			if !u.valid() || strings.HasPrefix(u.Sense, "chunk:") || strings.HasPrefix(u.Sense, "manual:") ||
				u.Start < cursor || !u.Matches(units) {
				return fmt.Errorf("line %d: incorrect or overlapping UTF-16 range [%d,%d)", i+1, u.Start, u.End)
			}
			cursor = u.End
			used = true
		}
		if len(l.Chunks) > 8 {
			return fmt.Errorf("line %d: too many chunks", i+1)
		}
		for j, c := range l.Chunks {
			if c.BaseMeaning != "" || !c.valid() || !c.Matches(units) || c.Lemma != c.Surface ||
				c.Sense != ChunkSense(p.ID, i, c.Start, c.End) ||
				!strings.ContainsFunc(c.Meaning, func(r rune) bool { return unicode.Is(unicode.Hangul, r) }) {
				return fmt.Errorf("line %d: invalid chunk [%d,%d)", i+1, c.Start, c.End)
			}
			if j > 0 {
				previous := l.Chunks[j-1]
				if c.Start < previous.Start || (c.Start == previous.Start && c.End >= previous.End) {
					return fmt.Errorf("line %d: chunks must be ordered by start ascending, end descending", i+1)
				}
			}
			for _, u := range l.Uses {
				if c.Start == u.Start && c.End == u.End {
					return fmt.Errorf("line %d: chunk duplicates usage range", i+1)
				}
			}
		}
	}
	if !mine || !other || !used {
		return errors.New("both speakers and at least one expression required")
	}
	if p.Study != nil {
		return p.Study.validate(p)
	}
	return nil
}

// Duplicate keys and case-folded names could validate in Go but index
// differently in SQLite, which queries the sender's original payload.
func DecodeEvent(data []byte) (Event, error) {
	var e Event
	if err := json.Unmarshal(data, &e, json.RejectUnknownMembers(true)); err != nil {
		return Event{}, err
	}
	if e.Kind == "generation" {
		// Zero daily means paused, so distinguish a missing value from zero.
		// Decode the exact shape to reject unrelated fields even when empty.
		var required struct {
			ID         string  `json:"id"`
			Stream     *string `json:"stream"`
			Sequence   *int64  `json:"sequence"`
			Lang       string  `json:"lang"`
			Kind       string  `json:"kind"`
			At         int64   `json:"at"`
			Day        string  `json:"day"`
			Generation *struct {
				Daily       *int `json:"daily"`
				UnreadLimit *int `json:"unreadLimit"`
			} `json:"generation"`
		}
		if err := json.Unmarshal(data, &required, json.RejectUnknownMembers(true)); err != nil {
			return Event{}, err
		}
		if required.Generation == nil || required.Generation.Daily == nil || required.Generation.UnreadLimit == nil {
			return Event{}, errors.New("missing generation settings")
		}
	}
	if e.Source != nil {
		// Unlike Progress, Source has no default coordinates. Both zeroes
		// are meaningful, so checking the decoded integers is insufficient.
		var required struct {
			Kanji struct {
				Meaning *string `json:"meaning"`
			} `json:"kanji"`
			Source struct {
				Line  *int `json:"line"`
				Usage struct {
					Start       *int    `json:"start"`
					BaseMeaning *string `json:"baseMeaning"`
				} `json:"usage"`
			} `json:"source"`
		}
		if err := json.Unmarshal(data, &required); err != nil {
			return Event{}, err
		}
		// Android requires a string, including "" for a reading-only card.
		if e.Kanji != nil && required.Kanji.Meaning == nil {
			return Event{}, errors.New("missing kanji meaning")
		}
		// Android distinguishes an explicit empty string from a missing or null meaning.
		if base := required.Source.Usage.BaseMeaning; base != nil && !filled(*base) {
			return Event{}, errors.New("empty source base meaning")
		}
		if required.Source.Line == nil || required.Source.Usage.Start == nil {
			return Event{}, errors.New("missing source line or selection start")
		}
	}
	return e, nil
}

func (m *Memory) valid(word string) bool {
	if m == nil || m.WordID != word || !filled(word, m.Direction, m.Algorithm, m.Parameters) {
		return false
	}
	if m.LastReview == nil {
		return (m.Phase == nil || *m.Phase == "NEW") &&
			m.Rating == 0 && m.Due == 0 && m.Stability == 0 && m.Difficulty == 0
	}
	return *m.LastReview > 0 && m.Due > *m.LastReview && m.validReviewRating() &&
		m.Stability > 0 && m.Difficulty >= 1 && m.Difficulty <= 10
}

// Events can arrive out of order. Check the resulting snapshot independently
// of previous grades and leave legacy phase inference to the scheduler.
func (m *Memory) validReviewRating() bool {
	if m.Phase == nil {
		return m.Rating >= 1 && m.Rating <= 4
	}
	switch *m.Phase {
	case "LEARNING_1", "RELEARNING":
		return m.Rating == 1 || m.Rating == 2
	case "LEARNING_2":
		return m.Rating == 2 || m.Rating == 3
	case "REVIEW":
		return m.Rating >= 2 && m.Rating <= 4
	default:
		return false
	}
}

// CompletedAt can survive later opens and playback. Only the explicit
// completion event sets it to the event time or clears it.
func (p *Progress) validFor(e Event) bool {
	if p == nil || p.PracticeID != e.PracticeID || p.Line < 0 || p.Offset < 0 ||
		(p.FirstAt == nil) != (p.LastAt == nil) {
		return false
	}
	if e.Kind == "completion" || p.CompletedAt != nil {
		if p.FirstAt == nil || *p.FirstAt <= 0 || *p.LastAt <= 0 {
			return false
		}
		if p.CompletedAt != nil && (*p.CompletedAt <= 0 || e.Kind == "completion" && *p.CompletedAt != e.At) {
			return false
		}
	}
	return e.Kind != "open" || p.LastAt != nil && *p.LastAt == e.At
}

func (e Event) Validate() error {
	if k := e.Kanji; k != nil {
		r, n := utf8.DecodeRuneInString(k.Glyph)
		if e.Kind != "collect" || e.Source == nil || e.Lang != "ja" || n != len(k.Glyph) ||
			!unicode.Is(unicode.Han, r) || (k.Meaning != "" && !filled(k.Meaning)) ||
			(!strings.Contains(e.Source.Usage.Surface, k.Glyph) && !strings.Contains(e.Source.Usage.Lemma, k.Glyph)) {
			return errors.New("invalid kanji selection")
		}
	}
	if (e.Stream == nil) != (e.Sequence == nil) || e.Stream != nil && (!streamPattern.MatchString(*e.Stream) || *e.Sequence < 1) {
		return errors.New("invalid event stream or sequence")
	}
	_, err := time.Parse(time.DateOnly, e.Day)
	if err != nil || !validDocumentID(e.ID) || !validLanguage(e.Lang) || e.At <= 0 {
		return errors.New("invalid event metadata")
	}
	practice := validDocumentID(e.PracticeID)
	if e.Kind != "grade" && (e.Rating != 0 || e.Direction != "" || e.Algorithm != "" || e.Parameters != "") {
		return errors.New("unexpected grading fields")
	}
	member := e.Kind == "addMember" || e.Kind == "removeMember"
	if e.Kind != "collect" && e.Kind != "grade" && e.Memory != nil ||
		e.Kind != "collect" && e.Kind != "grade" && !member && e.WordID != "" {
		return errors.New("unexpected word or memory")
	}
	if e.Kind != "deleteFolder" && !member && e.FolderID != "" {
		return errors.New("unexpected folder ID")
	}
	if e.Kind != "generation" && e.Generation != nil {
		return errors.New("unexpected generation settings")
	}
	switch e.Kind {
	case "generation":
		g := e.Generation
		if e.PracticeID == "" && e.Progress == nil && e.Source == nil && e.Folder == nil &&
			g != nil && g.Daily >= 0 && g.Daily <= 10 && g.UnreadLimit >= 1 && g.UnreadLimit <= 100 {
			return nil
		}
	case "open", "position", "bookmark", "repeat", "play", "completion":
		if practice && e.Folder == nil && e.Source == nil && e.Progress.validFor(e) {
			return nil
		}
	case "lookup", "collect":
		s := e.Source
		if practice && e.Folder == nil && e.Progress == nil && s != nil && s.PracticeID == e.PracticeID &&
			s.Line >= 0 && s.Usage.valid() && (e.Kind == "lookup" || e.Memory.valid(e.WordID)) {
			return nil
		}
	case "folder":
		f := e.Folder
		if e.PracticeID == "" && e.Progress == nil && e.Source == nil && f != nil && validDocumentID(f.ID) &&
			filled(f.Name) && f.WordIDs != nil && len(f.WordIDs) <= 1 &&
			(len(f.WordIDs) == 0 || validDocumentID(f.WordIDs[0])) {
			return nil
		}
	case "deleteFolder":
		if e.PracticeID == "" && e.Progress == nil && e.Source == nil && e.Folder == nil && validDocumentID(e.FolderID) {
			return nil
		}
	case "addMember", "removeMember":
		if e.PracticeID == "" && e.Progress == nil && e.Source == nil && e.Folder == nil &&
			validDocumentID(e.FolderID) && validDocumentID(e.WordID) {
			return nil
		}
	case "grade":
		m := e.Memory
		if e.PracticeID == "" && e.Progress == nil && e.Source == nil && e.Folder == nil &&
			m.valid(e.WordID) && m.LastReview != nil && *m.LastReview == e.At &&
			m.Rating == e.Rating && m.Direction == e.Direction && m.Algorithm == e.Algorithm && m.Parameters == e.Parameters {
			return nil
		}
	}
	return fmt.Errorf("invalid %q event", e.Kind)
}
