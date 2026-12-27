package review

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/lessontest"
	"github.com/miinhho/personal-language-study-app/backend/internal/lexicon"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestReviewPromptUsesSelectedDictionarySense(t *testing.T) {
	db := lessontest.NewLexicon(t, ":memory:")
	if _, err := db.Exec(`INSERT INTO senses VALUES ('film','ja','撮る','to film','とる'),('photo','ja','撮る','to photograph','とる'),('empty','ja','撮る',' ','とる');
    WITH RECURSIVE alternatives(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM alternatives WHERE i<20)
    INSERT INTO senses SELECT 'alt-'||i,'ja','撮る','alternative '||i,'とる' FROM alternatives;
    INSERT INTO usage_hints VALUES ('photo','verb','','写真を撮る');`); err != nil {
		t.Fatal(err)
	}
	p := wire.Practice{ID: "internal-job-id", Lang: "ja", Category: "여행·숙박", Title: "사진 요청", Situation: "사진을 찍어도 되는지 묻는다.", Lines: []wire.Line{
		{Mine: true, Text: "写真を撮ってもいいですか。", Reading: "しゃしんをとってもいいですか。", Translation: "사진을 찍어도 될까요?", Uses: []wire.Usage{{Surface: "撮って", Lemma: "撮る", Sense: "photo", Meaning: "촬영하다", Start: 3, End: 6}}, Chunks: []wire.Usage{{Surface: "撮ってもいいですか", Meaning: "찍어도 될까요?", Start: 3, End: 12, Sense: "chunk:internal-job-id:0:3:12"}}},
		{Text: "撮ってください。", Reading: "とってください。", Translation: "찍어 주세요.", Uses: []wire.Usage{{Surface: "撮って", Lemma: "撮る", Sense: "photo", Meaning: "찍어", Start: 0, End: 3}}},
	}}
	prompt, err := reviewPrompt(t.Context(), db, p, []string{"카메라 고르기"})
	if err != nil {
		t.Fatal(err)
	}
	_, raw, ok := strings.Cut(prompt, "Review data: ")
	if !ok || strings.Contains(raw, p.ID) {
		t.Fatal("missing review data or leaked internal IDs", raw)
	}
	var data struct {
		Introduction string
		Transcript   []string
		SpeakerIDs   []string
		Cards        []struct {
			Front, Back   string
			Line, Start   int
			ProposedSense *struct {
				lexicon.Sense
				PartOfSpeech, Example string
			}
		}
		Lang         string
		Annotations  []struct{ Translation, Reading string }
		Recent       []string
		Alternatives []lexicon.Sense
	}
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		t.Fatal(err)
	}
	if strings.Join(data.SpeakerIDs, "") != "AB" {
		t.Fatal(data.SpeakerIDs)
	}
	if data.Introduction != p.Situation || len(data.Transcript) != 2 || data.Transcript[0] != p.Lines[0].Text || data.Transcript[1] != p.Lines[1].Text {
		t.Fatal(raw)
	}
	if len(data.Cards) != 3 {
		t.Fatal(raw)
	}
	word, phrase, repeated := data.Cards[0], data.Cards[1], data.Cards[2]
	if word.Front != "撮って" || word.Back != "촬영하다" || word.Line != 0 || word.Start != 3 ||
		phrase.Front != "撮ってもいいですか" || phrase.Back != "찍어도 될까요?" || phrase.Line != 0 || phrase.Start != 3 || phrase.ProposedSense != nil ||
		repeated.Front != "撮って" || repeated.Back != "찍어" || repeated.Line != 1 || repeated.Start != 0 {
		t.Fatal(data.Cards)
	}
	for _, i := range []int{0, 2} {
		hit := data.Cards[i].ProposedSense
		if hit == nil || hit.ID != "photo" || hit.Lemma != "撮る" || hit.Gloss != "to photograph" || hit.PartOfSpeech != "verb" || hit.Example != "写真を撮る" || hit.Reading != "とる" {
			t.Fatalf("missing independent dictionary evidence: %+v", hit)
		}
	}
	if len(data.Alternatives) != 21 || data.Alternatives[20].ID != "film" || data.Alternatives[20].Gloss != "to film" {
		t.Fatal(data.Alternatives)
	}
	if data.Lang != "ja" || len(data.Recent) != 1 || data.Recent[0] != "카메라 고르기" || len(data.Annotations) != 2 || data.Annotations[0].Translation != p.Lines[0].Translation || data.Annotations[1].Reading != p.Lines[1].Reading {
		t.Fatal(raw)
	}
	for _, sense := range []string{"empty", "missing"} {
		p.Lines[0].Uses[0].Sense = sense
		prompt, err = reviewPrompt(t.Context(), db, p, nil)
		if err == nil || prompt != "" || sense == "missing" && !errors.Is(err, sql.ErrNoRows) {
			t.Fatal(sense, err, prompt)
		}
	}
}
