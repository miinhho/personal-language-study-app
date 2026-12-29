package publication

import (
	"encoding/json/v2"
	"fmt"
	"math"
	"unicode/utf16"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

// A manual selection can span the whole line. Collection sends its surface,
// lemma and translation as well as a memory snapshot. Check this only when
// publishing new material, so existing records remain readable and recoverable.
func checkCollectTransferSize(p wire.Practice) error {
	const maxEventBytes = 1_047_000 // Android's event document budget
	const metadataMargin = 128      // JSON number formatting and future clock values
	const uuid = "00000000-0000-0000-0000-000000000000"
	lastReview := int64(math.MaxInt64)
	for i, line := range p.Lines {
		units := len(utf16.Encode([]rune(line.Text)))
		// Use the largest coordinate width for both ends of a manual selection.
		usage := wire.Usage{Start: 0, End: units, Surface: line.Text, Lemma: line.Text,
			Sense: fmt.Sprintf("manual:%s:%d:%d:%d", p.ID, i, units, units), Meaning: line.Translation}
		event := wire.Event{ID: uuid, Lang: p.Lang, Kind: "collect", At: math.MaxInt64,
			Stream: new("00000000000000000000000000000000"), Sequence: new(int64(math.MaxInt64)),
			Day: "9999-12-31", PracticeID: p.ID, WordID: uuid,
			Source: &wire.Source{PracticeID: p.ID, Line: i, Usage: usage},
			Memory: &wire.Memory{WordID: uuid, Direction: "recognition", Stability: math.MaxFloat64,
				Difficulty: math.MaxFloat64, LastReview: &lastReview, Due: math.MaxInt64,
				Rating: 4, Algorithm: "FSRS-6", Parameters: "default-v1"}}
		payload, err := json.Marshal(event)
		if err != nil {
			return err
		}
		if len(payload)+metadataMargin > maxEventBytes {
			return fmt.Errorf("line %d: manual collection exceeds the %d-byte event budget", i, maxEventBytes)
		}
	}
	return nil
}
