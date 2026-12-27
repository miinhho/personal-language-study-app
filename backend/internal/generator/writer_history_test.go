package generator

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/learner"
	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
)

// Decode the wire names independently of the structs that encode the prompt.
type writerAssignment struct {
	Category    string   `json:"category"`
	Interaction string   `json:"interaction"`
	Situations  []string `json:"recentSituations"`
	Stock       []string `json:"stockLemmas"`
	Recent      []struct {
		Mine     bool     `json:"mine"`
		Text     string   `json:"text"`
		Category string   `json:"category"`
		Turns    []string `json:"learnerTurns"`
	} `json:"recentOpenings"`
}

func TestWriterHistoryAcrossPublicationDays(t *testing.T) {
	for _, lang := range []string{"en", "ja"} {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()
			testWriterHistory(t, lang)
		})
	}
}

func testWriterHistory(t *testing.T, lang string) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "study.sqlite")
	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if db != nil {
			db.Close()
		}
	}()
	lex := lessontest.Lexicon(t)
	now := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	_, err = db.Exec(fmt.Sprintf(`INSERT INTO events(id,payload,received_at) VALUES
        ('one','{"kind":"generation","lang":%q,"at":1,"day":"2026-12-31","generation":{"daily":1,"unreadLimit":21}}',1),
        ('three','{"kind":"generation","lang":%q,"at":2,"day":"2027-01-02","generation":{"daily":3,"unreadLimit":21}}',2)`, lang, lang))
	if err != nil {
		t.Fatal(err)
	}
	categories := lesson.Categories()
	if lang == "ja" {
		half := len(categories) / 2
		categories = append(categories[half:], categories[:half]...)
	}
	var activities []string
	var lastTurns, stock []string
	var lastSituation string
	interrupted := errors.New("offline")
	var pending string
	publisher := Publisher{Now: func() time.Time { return now }, Request: func(_ context.Context, prompt string) (string, error) {
		switch {
		case strings.HasPrefix(prompt, "Review one"):
			return strings.Replace(approveLesson, `[["B"],["A"]]`, `[["B"],["A"],["B"]]`, 1), nil
		case strings.HasPrefix(prompt, "You are a critical native dialogue editor"):
			return `{"turns":["언제 만날 수 있나?","시간을 제안했다.","시간을 합의했다."],"gap":""}`, nil
		}
		_, raw, ok := strings.Cut(prompt, "Production data: ")
		var in struct {
			Assignment writerAssignment `json:"assignment"`
		}
		if !ok || !strings.HasPrefix(prompt, "Produce one short dialogue") {
			t.Fatalf("unexpected writer request: %.100s", prompt)
		}
		if err := json.Unmarshal([]byte(raw), &in); err != nil {
			t.Fatal(err)
		}
		a := in.Assignment
		n := len(activities)
		if a.Category != categories[n%len(categories)] {
			t.Fatalf("slot %d: got category %q", n, a.Category)
		}
		// Visit all nine activities before repeating one. When a topic comes
		// back around, the learner should do something different with it.
		if a.Interaction == "" || slices.Contains(activities[max(0, n-8):], a.Interaction) ||
			(n >= len(categories) && a.Interaction == activities[n-len(categories)]) {
			t.Fatalf("slot %d: missing or repeated activity %q", n, a.Interaction)
		}
		if len(a.Recent) != min(n, 12) {
			t.Fatalf("slot %d: received %d recent openings", n, len(a.Recent))
		}
		if !slices.Equal(a.Stock, stock) {
			t.Fatalf("slot %d: expected unread lemmas %q, got %q", n, stock, a.Stock)
		}
		if len(a.Situations) != min(n, 12) || (n > 0 && a.Situations[0] != lastSituation) {
			t.Fatalf("slot %d: expected recent situations starting with %q, got %q", n, lastSituation, a.Situations)
		}
		if n > 0 {
			latest := a.Recent[0]
			if !latest.Mine || latest.Text != lastTurns[0] || latest.Category != categories[(n-1)%len(categories)] || !slices.Equal(latest.Turns, lastTurns) {
				t.Fatalf("slot %d: expected most recent learner turns %q, got %+v", n, lastTurns, latest)
			}
		}
		if n == 3 {
			if pending == "" {
				pending = raw
				return "", interrupted
			}
			if raw != pending {
				t.Fatal("restart changed the pending assignment")
			}
		}
		activities = append(activities, a.Interaction)
		d := historyDialogue(lang, a.Category, n)
		lastSituation = d.Situation
		stock = []string{d.Lines[0].Uses[0].Lemma}
		lastTurns = []string{d.Lines[0].Text, d.Lines[2].Text}
		data, err := json.Marshal(d)
		now = now.Add(time.Second)
		return string(data), err
	}}
	openToday := func() {
		t.Helper()
		_, err := db.Exec(`INSERT INTO events(id,payload,received_at)
            SELECT id,json_object('kind','open','lang',lang,'practiceId',id,'at',created_at),1
            FROM practices WHERE created_at>=? AND NOT EXISTS(SELECT 1 FROM events e WHERE e.id=practices.id)`, now.Truncate(24*time.Hour).UnixMilli())
		if err != nil {
			t.Fatal(err)
		}
	}
	// Cross the 100-item scene history window with both short and multi-slot days.
	for day := range 36 {
		stock = nil
		want := 3
		if day < 2 {
			want = 1
		}
		err = publisher.Daily(ctx, db, lex, lang)
		if day == 2 {
			if !errors.Is(err, interrupted) {
				t.Fatal("expected interruption", err)
			}
			// Reading the first publication changes the live stock. Restart
			// must still use the checkpointed prompt for the interrupted slot.
			openToday()
			want--
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			db, err = database.Open(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			err = publisher.Daily(ctx, db, lex, lang)
		}
		if err != nil {
			t.Fatal(err)
		}
		if got, err := learner.Unread(ctx, db, lang); err != nil || got != want {
			t.Fatal(day, got, err)
		}
		openToday()
		now = now.AddDate(0, 0, 1)
	}
}

func historyDialogue(lang, category string, n int) lesson.Draft {
	d := lessontest.Draft(category)
	d.Situation = fmt.Sprintf("약속 잡기 %d", n)
	d.Lines = append(d.Lines, lesson.Line{Mine: true, Text: fmt.Sprintf("See you in %d minutes!", n+2), Translation: "이따 봐!", Uses: []lesson.Use{}, Chunks: []lesson.Chunk{}})
	if lang == "ja" {
		d.Lines[0] = lesson.Line{Mine: true, Text: "間に合う？", Reading: "まにあう？", Translation: "늦지 않겠어?",
			Uses:   []lesson.Use{{Surface: "間に合う", Lemma: "間に合う", Sense: "arrive", Meaning: "시간에 맞추다"}},
			Chunks: []lesson.Chunk{{Surface: "間に合う？", Meaning: "늦지 않겠어?"}}}
		d.Lines[1].Text, d.Lines[1].Reading = "もちろん。", "もちろん。"
		// Use distinct kana station names to preserve valid readings.
		station := fmt.Sprintf("%c%c", []rune("あいうえおかきくけこさ")[n/10], []rune("まみむめもやゆよらり")[n%10])
		d.Lines[2].Text, d.Lines[2].Reading = "じゃあ、"+station+"駅で。", "じゃあ、"+station+"えきで。"
	}
	return d
}
