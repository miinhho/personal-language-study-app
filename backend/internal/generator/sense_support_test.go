package generator

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/wire"
)

func supportLexicon(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec(`CREATE TABLE senses(id,lang,lemma,gloss,reading);
		CREATE TABLE forms(lemma,sense);
		CREATE TABLE relations(source,target,kind,score);
		CREATE TABLE usage_hints(sense,part_of_speech,register_note,synset_example);
		INSERT INTO senses VALUES ('rail','en','train','railway cars',''),('teach','en','train','teach skills','');
		INSERT INTO usage_hints VALUES ('rail','noun','','last train'),('teach','verb','','');`)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestSelectedSenseSupportAcrossWriterAndReview(t *testing.T) {
	ctx := t.Context()
	lex := supportLexicon(t)
	if _, err := lex.Exec(`INSERT INTO senses VALUES
		('locomotive','en','locomotive','railway engine',''),
		('foreign','ja','別','different',''),
		('other','en','other','unrelated','');
		INSERT INTO relations VALUES ('rail','locomotive','synonym',1),
		('rail','foreign','synonym',1),('rail','other','antonym',1),
		('teach','other','synonym',1),('rail','other','similar',1);`); err != nil {
		t.Fatal(err)
	}
	scenes := []sceneBrief{testSceneBrief("교통", "rail")}
	support, err := writerSupport(ctx, lex, "en", scenes)
	if err != nil {
		t.Fatal(err)
	}
	got := support["rail"]
	if got.Example != "last train" || len(got.Synonyms) != 1 || got.Synonyms[0] != "locomotive" || len(support) != 1 {
		t.Fatalf("unexpected selected evidence: %+v", support)
	}
	p := plan{Curriculum: curriculum{Candidates: []curriculumSense{{Sense: "rail", Lemma: "train", Gloss: "railway cars"}}}}
	prompt, err := p.writeSlots("en", scenes, nil, 1, support)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"synsetExample":"last train"`, `"synonyms":["locomotive"]`} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("writer missing %s", want)
		}
	}
	practice := wire.Practice{Lang: "en", Lines: []wire.Line{{Text: "The train is here.", Translation: "기차가 왔어요.", Uses: []wire.Usage{{Surface: "train", Lemma: "train", Sense: "rail", Meaning: "기차"}}}}}
	for _, blind := range []bool{false, true} {
		prompt, err = reviewPrompt(ctx, lex, []wire.Practice{practice}, blind)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{`"synsetExample":"last train"`, `"synonyms":["locomotive"]`, "Reconstruct each original line's intent independently"} {
			if !strings.Contains(prompt, want) {
				t.Fatalf("blind=%v review missing %s", blind, want)
			}
		}
		if !blind && !strings.Contains(prompt, `"otherSenses":["teach skills"]`) {
			t.Fatal("missing same-headword contrast")
		}
	}
}

func TestSenseSupportWithoutRelations(t *testing.T) {
	lex := supportLexicon(t)
	if _, err := lex.Exec(`DROP TABLE relations`); err != nil {
		t.Fatal(err)
	}
	support, err := dictionarySupport(t.Context(), lex, "en", "rail")
	if err != nil || support.Example != "last train" || len(support.Synonyms) != 0 {
		t.Fatalf("%+v, %v", support, err)
	}
}
