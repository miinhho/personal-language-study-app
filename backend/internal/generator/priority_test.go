package generator

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

func TestPriorityRefillPublishesOneSlotAndDoesNotRepeatCoveredTarget(t *testing.T) {
	t.Setenv("STUDY_SCENE_PYTHON", "")
	ctx, lex := t.Context(), lexicon(t)
	db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
	if _, err := db.Exec(`INSERT INTO situations VALUES(1,'교통','역에서'),(2,'일상','집에서');
        INSERT INTO practices VALUES('old','en','기차',1,1,'old'),('stock','en','집',2,2,'stock');
        INSERT INTO utterances VALUES('old',0,1,'train','기차','');
        INSERT INTO usages VALUES('old',0,0,5,'train','train','rail','기차');
        INSERT INTO events VALUES
          ('open','{"kind":"open","lang":"en","practiceId":"old","at":1,"progress":{"line":0}}',1),
          ('collect','{"kind":"collect","lang":"en","practiceId":"old","wordId":"w","at":2,"source":{"line":0,"usage":{"sense":"rail","lemma":"train"}}}',2),
          ('grade','{"kind":"grade","lang":"en","wordId":"w","at":3,"rating":1,"memory":{"due":9999999999999}}',3);`); err != nil {
		t.Fatal(err)
	}
	learnerDraft := strings.NewReplacer(`"mine":false`, `"mine":"swap"`, `"mine":true`, `"mine":false`).Replace(draft)
	learnerDraft = strings.ReplaceAll(learnerDraft, `"mine":"swap"`, `"mine":true`)
	var calls atomic.Int32
	s := StockSource{Planned: true, Request: func(_ context.Context, prompt string) (string, error) {
		calls.Add(1)
		switch {
		case strings.HasPrefix(prompt, "Plan "):
			return sceneTestJSON(t, testSceneBrief("교통", "rail")), nil
		case strings.Contains(prompt, "Editorial data:"):
			return batchEditorAccept(t, learnerDraft), nil
		case strings.Contains(prompt, "Review data:"):
			return `[{"index":0,"accepted":true,"reason":""}]`, nil
		case strings.Contains(prompt, "Release data:"):
			return releaseApproval(1), nil
		case strings.Contains(prompt, "Writing data:"):
			return plannedLines(t, learnerDraft), nil
		default:
			return "", errors.New("unexpected prompt")
		}
	}}
	if err := s.RefillPriority(ctx, db, lex, "en", 4); err != nil {
		t.Fatal(err)
	}
	if n, err := database.Unread(ctx, db, "en"); err != nil || n != 2 {
		t.Fatalf("stock=%d err=%v", n, err)
	}
	before := calls.Load()
	if before != 5 {
		t.Fatalf("expected one planned dialogue, got %d calls", before)
	}
	if err := s.RefillPriority(ctx, db, lex, "en", 4); err != nil || calls.Load() != before {
		t.Fatalf("covered target repeated: calls=%d err=%v", calls.Load(), err)
	}
}
