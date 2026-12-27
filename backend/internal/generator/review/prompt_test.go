package review

import (
	"database/sql"
	"encoding/json"
	"errors"
	_ "github.com/mattn/go-sqlite3"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/lesson"
	"github.com/miinhho/personal-language-study-app/backend/internal/lexicon"
	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func TestReviewPromptUsesSelectedDictionarySense(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(`CREATE TABLE senses(id TEXT PRIMARY KEY,lang TEXT,lemma TEXT,gloss TEXT,reading TEXT);
    CREATE TABLE usage_hints(sense TEXT,part_of_speech TEXT,register_note TEXT,synset_example TEXT);
    INSERT INTO senses VALUES ('film','ja','撮る','to film','とる'),('photo','ja','撮る','to photograph','とる'),('empty','ja','撮る','','とる');
    WITH RECURSIVE alternatives(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM alternatives WHERE i<20)
    INSERT INTO senses SELECT 'alt-'||i,'ja','撮る','alternative '||i,'とる' FROM alternatives;
    INSERT INTO usage_hints VALUES ('photo','verb','','写真を撮る');`); err != nil {
		t.Fatal(err)
	}
	p := wire.Practice{ID: "internal-job-id", Lang: "ja", Category: "여행·숙박", Title: "사진 요청", Situation: "사진을 찍어도 되는지 묻는다.", Lines: []wire.Line{
		{Mine: true, Text: "写真を撮ってもいいですか。", Reading: "しゃしんをとってもいいですか。", Translation: "사진을 찍어도 될까요?", Uses: []wire.Usage{{Surface: "撮って", Lemma: "撮る", Sense: "photo", Meaning: "촬영하다", Start: 3, End: 6}}, Chunks: []wire.Usage{{Surface: "撮ってもいいですか", Meaning: "찍어도 될까요?", Start: 3, End: 12, Sense: "chunk:internal-job-id:0:3:12"}}},
		{Text: "はい。", Reading: "はい。", Translation: "네.", Uses: []wire.Usage{}},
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
		Cards        []struct{ Front, Back string }
		Lang         string
		Dialogue     lesson.Draft
		Recent       []string
		Dictionary   map[string]lexicon.UsageContext
	}
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		t.Fatal(err)
	}
	if strings.Join(data.SpeakerIDs, "") != "AB" {
		t.Fatal(data.SpeakerIDs)
	}
	if data.Introduction != p.Situation || len(data.Transcript) != 2 || data.Transcript[0] != p.Lines[0].Text || data.Transcript[1] != p.Lines[1].Text || len(data.Cards) == 0 || data.Cards[0].Front != p.Lines[0].Chunks[0].Surface || data.Cards[0].Back != "찍어도 될까요?" {
		t.Fatal(raw)
	}
	hit := data.Dictionary["photo"]
	if len(data.Dictionary) != 22 || data.Dictionary["film"].Target.Gloss != "to film" || hit.Target.Gloss != "to photograph" || hit.PartOfSpeech != "verb" || hit.SynsetExample != "写真を撮る" || hit.Target.Reading != "とる" {
		t.Fatalf("missing independent dictionary evidence: %+v", hit)
	}
	if data.Lang != "ja" || len(data.Recent) != 1 || data.Recent[0] != "카메라 고르기" || len(data.Dialogue.Lines) != 2 {
		t.Fatal(raw)
	}
	first := data.Dialogue.Lines[0]
	if len(first.Uses) != 1 || len(first.Chunks) != 1 || first.Uses[0].Meaning != "촬영하다" || first.Chunks[0].Meaning != "찍어도 될까요?" || first.Chunks[0].Start == nil || *first.Chunks[0].Start != 3 {
		t.Fatal(first)
	}
	for _, sense := range []string{"empty", "missing"} {
		p.Lines[0].Uses[0].Sense = sense
		prompt, err = reviewPrompt(t.Context(), db, p, nil)
		if err == nil || prompt != "" || sense == "missing" && !errors.Is(err, sql.ErrNoRows) {
			t.Fatal(sense, err, prompt)
		}
	}
}
