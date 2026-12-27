package publication

import (
	"encoding/json/v2"
	"os"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestNewPublicationLeavesRoomForManualCollection(t *testing.T) {
	raw, err := os.ReadFile("../../../contracts/practice.json")
	if err != nil {
		t.Fatal(err)
	}
	var original wire.Practice
	if err := json.Unmarshal(raw, &original); err != nil {
		t.Fatal(err)
	}
	if _, err := preparePractice(original); err != nil {
		t.Fatal(err)
	}
	for _, extra := range []string{strings.Repeat("역", 180_000), strings.Repeat(`"`, 270_000)} {
		p := original
		p.Lines = append([]wire.Line(nil), original.Lines...)
		p.Lines[0].Text += extra
		if err := p.Validate(); err != nil {
			t.Fatalf("existing records must remain valid: %v", err)
		}
		payload, err := json.Marshal(p)
		if err != nil || len(payload) >= maxPracticeBytes {
			t.Fatalf("fixture must fit the practice budget: %d, %v", len(payload), err)
		}
		if _, err := preparePractice(p); err == nil || !strings.Contains(err.Error(), "manual collection") {
			t.Fatalf("accepted a practice with an oversized collection: %v", err)
		}
	}
}
