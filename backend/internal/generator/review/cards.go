package review

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// The editor only receives findings grounded in this version of the dialogue.
type cardFinding struct {
	Line        *int   `json:"line"`
	Surface     string `json:"surface"`
	Field       string `json:"field"`
	Replacement string `json:"replacement"`
	Reason      string `json:"reason"`
}

func (f cardFinding) feedback(lines []wire.Line) (string, error) {
	if f.Line == nil || *f.Line < 0 || *f.Line >= len(lines) || strings.TrimSpace(f.Reason) == "" || strings.TrimSpace(f.Surface) == "" {
		return "", errors.New("incomplete card finding")
	}
	line := lines[*f.Line]
	if !strings.Contains(line.Text, f.Surface) {
		return "", errors.New("card evidence outside the cited line")
	}
	if f.Field != "remove" && strings.TrimSpace(f.Replacement) == "" {
		return "", errors.New("empty card correction")
	}
	var current *wire.Usage
	for _, u := range slices.Concat(line.Uses, line.Chunks) {
		if u.Surface == f.Surface {
			if current != nil {
				return "", errors.New("ambiguous card evidence")
			}
			current = &u
		}
	}
	if f.Field == "missing" {
		if current != nil {
			return "", errors.New("proposed card already present")
		}
	} else {
		if current == nil {
			return "", errors.New("no such card on cited line")
		}
		switch f.Field {
		case "boundary":
			if f.Replacement == current.Surface || !strings.Contains(line.Text, f.Replacement) {
				return "", errors.New("invalid boundary change")
			}
		case "meaning":
			if strings.TrimSpace(f.Replacement) == current.Meaning {
				return "", errors.New("unchanged meaning")
			}
		case "sense":
			if f.Replacement == current.Sense {
				return "", errors.New("unchanged sense")
			}
		case "remove":
			if f.Replacement != "" {
				return "", errors.New("removal cannot replace a card")
			}
		default:
			return "", errors.New("unknown card field")
		}
	}
	return fmt.Sprintf("Line %d, %s %q -> %q: %s", *f.Line, f.Field, f.Surface, f.Replacement, f.Reason), nil
}
