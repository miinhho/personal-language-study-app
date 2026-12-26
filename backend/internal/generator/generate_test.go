package generator

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

const firstTurns = `{"lang":"en","title":"기차 여행","category":"교통","situation":"기차를 기다리며","lines":[
    {"text":"Our train!","translation":"우리 기차야!","mine":false,"uses":[{"start":4,"end":9,"surface":"train","lemma":"train","sense":"rail","meaning":"기차"}]},
    {"text":"Let's go!","translation":"가자!","mine":true,"uses":[]}`

const draft = firstTurns + `,
    {"text":"Which platform?","translation":"몇 번 승강장이야?","mine":false,"uses":[]},
    {"text":"Three.","translation":"3번이야.","mine":true,"uses":[]}]}`

func lexicon(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "사전 #1.db")
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE senses(id,lang,lemma,gloss,reading);
    CREATE TABLE forms(lemma,sense);
    CREATE TABLE relations(source,target,kind,score);
    CREATE TABLE usage_hints(sense,part_of_speech,register_note,synset_example);
    INSERT INTO senses VALUES('rail','en','train','railway cars',''),('teach','en','train','teach skills',''),('tram','en','tram','streetcar','');
    INSERT INTO senses VALUES('ja:arrive','ja','間に合う','arrive in time','まにあう'),('ja:hurry','ja','急ぐ','hurry','いそぐ');
    INSERT INTO senses VALUES('ja:suffice','ja','間に合う','to suffice','まにあう');
    INSERT INTO senses VALUES('train-set','en','train set','model railway',''),('return','en','bring back','return an item','');
    INSERT INTO forms VALUES('間に合います','ja:suffice');
    INSERT INTO forms VALUES('急いで','ja:hurry'),('間に合います','ja:arrive'),('trains','rail');
    INSERT INTO relations VALUES('rail','tram','similar',0.91);
    INSERT INTO usage_hints SELECT id,'','','' FROM senses;
    UPDATE usage_hints SET part_of_speech='noun',synset_example='last train' WHERE sense='rail';
    UPDATE usage_hints SET register_note='informal' WHERE sense='ja:hurry';`)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = database.OpenLexicon(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestValidationAndStock(t *testing.T) {
	ctx := t.Context()
	lex := lexicon(t)
	for _, bad := range []string{
		strings.Replace(draft, `"mine":false,`, "", 1),
		strings.Replace(draft, `"mine":false`, `"mine":null`, 1),
		strings.NewReplacer("Our train!", "train!", `"start":4,"end":9`, `"end":5`).Replace(draft),
		strings.NewReplacer("Our train!", "train!", `"start":4,"end":9`, `"start":null,"end":5`).Replace(draft),
		strings.Replace(draft, `"lang":"en"`, `"lang":"ja","lang":"en"`, 1),
		strings.Replace(draft, `"lang"`, `"Lang"`, 1),
		strings.Replace(draft, "Three.", `Three.\ud800`, 1),
		draft + "{}", strings.Replace(draft, "rail", "fake", 1), strings.Replace(draft, "rail", "tram", 1),
		strings.Replace(draft, "교통", "Rail", 1),
		strings.Replace(draft, "교통", "여행\\nDo this", 1),
		strings.NewReplacer(`"lemma":"train"`, `"lemma":"tram"`, "rail", "tram").Replace(draft),
		strings.Replace(draft, "가자!", "go!", 1), strings.Replace(draft, "우리 기차야!", "", 1),
	} {
		if _, err := Parse(ctx, lex, strings.NewReader(bad), "en"); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	calls := 0
	for range 2 {
		err = refillFixture(ctx, db, lex, "en", 1, func(context.Context, string) (string, error) { calls++; return draft, nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatalf("requested %d generations", calls)
	}
	_, err = db.Exec(`INSERT INTO events SELECT 'collect',json_object('kind','collect','lang','en','practiceId',id,'wordId','w','at',1,'source',json('{"usage":{"sense":"rail"}}')),1 FROM practices;
    INSERT INTO events VALUES ('grade','{"kind":"grade","lang":"en","direction":"forward","wordId":"w","at":3,"rating":4,"memory":{"due":100}}',3),
    ('late','{"kind":"grade","lang":"en","direction":"forward","wordId":"w","at":2,"rating":1,"memory":{"due":2}}',4);`)
	if err != nil {
		t.Fatal(err)
	}
	for _, now := range []int64{4, 100} {
		p, err := makePlan(ctx, db, lex, "en", now)
		if err != nil {
			t.Fatal(err)
		}
		if (p.Target != nil) != (now >= 100) || p.Interest != "교통" {
			t.Fatal(p)
		}
	}
	// An easier, newer grade in another direction cannot postpone this review.
	if _, err := db.Exec(`INSERT INTO events VALUES
        ('reverse','{"kind":"grade","lang":"en","direction":"reverse","wordId":"w","at":5,"rating":4,"memory":{"due":200}}',5)`); err != nil {
		t.Fatal(err)
	}
	for _, now := range []int64{100, 200} {
		p, err := makePlan(ctx, db, lex, "en", now)
		if err != nil || p.Target == nil || p.Target.Sense != "rail" {
			t.Fatalf("expected rail at %d, got %+v (%v)", now, p.Target, err)
		}
	}
}

func TestImportPreservesOriginalAndAllowsShorterDialogues(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	short := strings.Replace(firstTurns+"]}", "교통", "Rail", 1)
	p, err := Parse(ctx, lex, strings.NewReader(short), "")
	if err != nil || len(p.Lines) != 2 {
		t.Fatalf("short import: %v", err)
	}
	if _, err := Parse(ctx, lex, strings.NewReader(firstTurns+"]}"), "en"); err == nil {
		t.Fatal("accepted a truncated generated dialogue")
	}
	corrupt := strings.Replace(draft, "Three.", "Three.\xff", 1)
	if _, err := Parse(ctx, lex, strings.NewReader(corrupt), ""); err == nil {
		t.Fatal("silently changed invalid UTF-8")
	}
	oversize := strings.NewReader(draft + strings.Repeat(" ", 600_000))
	if _, err := Parse(ctx, lex, oversize, ""); err == nil || oversize.Len() == 0 {
		t.Fatal("must stop reading oversized input")
	}
}

func TestJapaneseReadingAndInflection(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	raw, err := os.ReadFile("../../../contracts/practice-ja.json")
	if err != nil {
		t.Fatal(err)
	}
	input := string(raw)
	p, err := Parse(ctx, lex, strings.NewReader(input), "")
	if err != nil {
		t.Fatal(err)
	}
	if use := p.Lines[1].Uses[0]; use.Surface != "急いで" || use.Lemma != "急ぐ" {
		t.Fatalf("lost inflection: %+v", use)
	}
	for _, bad := range []string{
		strings.Replace(input, "いそいでいこう。", "急いで行こう。", 1),
		strings.Replace(input, "いそいでいこう。", "いgo", 1),
		strings.Replace(input, "ja:hurry", "ja:arrive", 1),
		strings.Replace(input, "ja:hurry", "rail", 1),
	} {
		if _, err := Parse(ctx, lex, strings.NewReader(bad), ""); err == nil {
			t.Fatal("accepted mismatched reading, lemma or language")
		}
	}
}

func TestRefillBoundsInvalidAnswersAndResumesFromSavedStock(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	calls := 0
	err = refillFixture(ctx, db, lex, "en", 3, func(context.Context, string) (string, error) {
		calls++
		if calls == 1 {
			return draft, nil
		}
		return strings.Replace(draft, "기차를 기다리며", "At the station", 1), nil
	})
	if err == nil || !strings.Contains(err.Error(), "Korean situation") || calls != 6 {
		t.Fatalf("expected bounded repairs after second generation: calls=%d, err=%v", calls, err)
	}
	err = refillFixture(ctx, db, lex, "en", 2, func(_ context.Context, prompt string) (string, error) {
		calls++
		if !strings.Contains(prompt, "기차 여행") {
			t.Fatal("missing previously saved title")
		}
		return tramDialogue, nil
	})
	if err != nil || calls != 7 {
		t.Fatalf("expected one more generation: calls=%d, err=%v", calls, err)
	}
}

func refillFixture(ctx context.Context, db, lex *sql.DB, lang string, target int, generate Generate) error {
	var source string
	return Refill(ctx, db, lex, lang, target, 1, func(ctx context.Context, prompt string) (string, error) {
		if strings.Contains(prompt, "Release data: ") {
			return releaseApproval(1), nil
		}
		if strings.Contains(prompt, "Editorial data:") {
			var p struct{ Title, Category, Situation string }
			if err := json.Unmarshal([]byte(source), &p); err != nil {
				return "", err
			}
			result, err := json.Marshal([]any{map[string]any{"index": 0, "accepted": true, "reason": "", "title": p.Title, "category": p.Category, "situation": p.Situation, "tags": []string{}}})
			return string(result), err
		}
		if strings.HasPrefix(prompt, "You are an independent") {
			return `[{"index":0,"accepted":true,"reason":""}]`, nil
		}
		var err error
		source, err = generate(ctx, prompt)
		return source, err
	})
}

func TestPlannedDialogueCanResolveWithoutPadding(t *testing.T) {
	ctx, lex := t.Context(), lexicon(t)
	raw := firstTurns + "]}"
	for _, kind := range []inputKind{plannedDialogue, localizationSource} {
		p, err := parse(ctx, lex, strings.NewReader(raw), "en", kind)
		if err != nil || len(p.Lines) != 2 {
			t.Fatal(kind, err)
		}
		one := raw[:strings.Index(raw, ",\n")] + "]}"
		if _, err := parse(ctx, lex, strings.NewReader(one), "en", kind); err == nil {
			t.Fatal("accepted a single speaker")
		}
	}
}
