package generator

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

const tramDialogue = `{"lang":"en","title":"전차 소음 확인","category":"일상","situation":"이사 전에 창밖의 전차 소음을 묻는다","lines":[
 {"text":"Is it noisy here?","translation":"여기 시끄러워요?","mine":true,"uses":[]},
 {"text":"The tram can be loud.","translation":"전차 소리가 클 때가 있어요.","mine":false,"uses":[{"start":4,"end":8,"surface":"tram","lemma":"tram","sense":"tram","meaning":"전차"}]},
 {"text":"Even at night?","translation":"밤에도요?","mine":true,"uses":[]},
 {"text":"No, it stops at nine.","translation":"아니요, 아홉 시에 끊겨요.","mine":false,"uses":[]}]}`

func TestNoveltyUsesSenseNotSpellingAndExemptsReviewTargets(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	db := studyDB(t, filepath.Join(t.TempDir(), "stock.sqlite"))
	first, err := Parse(ctx, lex, strings.NewReader(draft), "en")
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Save(ctx, db, first); err != nil {
		t.Fatal(err)
	}
	p, err := makePlan(ctx, db, lex, "en", 1)
	if err != nil {
		t.Fatal(err)
	}
	other, err := Parse(ctx, lex, strings.NewReader(newEnglish), "en")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.validate(other); err == nil {
		t.Fatal("same sense under another title")
	}
	sameSpelling := wire.Usage{Lemma: "train", Sense: "teach"}
	other.Lines[2].Uses = []wire.Usage{sameSpelling}
	if err := p.validate(other); err != nil {
		t.Fatal(err)
	}
	other.Lines[2].Uses = nil
	p.Target = &reviewTarget{Sense: "rail", Lemma: "train"}
	if err := p.validate(other); err != nil {
		t.Fatal(err)
	}
	recordReview(t, db, first, 4)
	p, err = makePlan(ctx, db, lex, "en", 10)
	if err != nil || p.stockSenses["rail"] {
		t.Fatalf("opened practice still blocks new lessons: %v", err)
	}
}

func TestBatchCannotFillTwoSlotsWithOneSense(t *testing.T) {
	accepted, err := reviewGroup(t.Context(), lexicon(t), "en", plan{}, 2, "["+draft+","+newEnglish+"]", func(_ context.Context, prompt string) (string, error) {
		switch {
		case strings.Contains(prompt, "Editorial data:"):
			return batchEditorAccept(t, draft, newEnglish), nil
		case strings.Contains(prompt, "Release data:"):
			return releaseApproval(2), nil
		default:
			return `[{"index":0,"accepted":true,"reason":""},{"index":1,"accepted":true,"reason":""}]`, nil
		}
	})
	if len(accepted) != 1 || err == nil || !strings.Contains(err.Error(), "already in unread stock") {
		t.Fatalf("accepted=%d err=%v", len(accepted), err)
	}
}
