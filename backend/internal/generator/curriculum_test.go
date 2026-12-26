package generator

import (
	"database/sql"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

func curriculumVector(x, y float32) []byte {
	v := make([]byte, 384*4)
	binary.LittleEndian.PutUint32(v, math.Float32bits(x))
	binary.LittleEndian.PutUint32(v[4:], math.Float32bits(y))
	return v
}

func TestCurriculumUsesObservedSensesAndRatings(t *testing.T) {
	ctx := t.Context()
	db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
	lex, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "lex.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer lex.Close()
	_, err = lex.Exec(`CREATE TABLE senses(id TEXT,lang TEXT,lemma TEXT,gloss TEXT);
	    CREATE TABLE relations(source TEXT,target TEXT,kind TEXT,score REAL);
	    CREATE TABLE embeddings(sense TEXT,vector BLOB);
	    INSERT INTO senses VALUES
	    ('a','en','arrive','reach a place'),('b','en','leave','go away'),
	    ('c','en','reach','arrive at'),('d','en','depart','leave a place'),
	    ('e','en','wait','stay until'),('j','ja','待つ','wait');
	    INSERT INTO relations VALUES
	    ('a','b','antonym',1),('a','c','synonym',1),
	    ('a','d','embedding',0.8),('a','e','embedding',0.7),
	    ('a','j','embedding',1),('a','e','related',0.5);
	    CREATE TABLE usage_hints(sense TEXT PRIMARY KEY,part_of_speech TEXT,register_note TEXT);
	    INSERT INTO usage_hints VALUES
	      ('c','verb','ordinary arrival'),('b','verb','departure contrast');`)
	if err != nil {
		t.Fatal(err)
	}
	for id, v := range map[string][]byte{
		"a": curriculumVector(1, 0), "b": curriculumVector(0, 1),
		"c": curriculumVector(0.9, float32(math.Sqrt(0.19))),
		"d": curriculumVector(0.8, 0.6), "e": curriculumVector(0.6, 0.8),
	} {
		if _, err := lex.Exec("INSERT INTO embeddings VALUES(?,?)", id, v); err != nil {
			t.Fatal(err)
		}
	}
	_, err = db.Exec(`INSERT INTO situations VALUES(1,'여행','도착');
	    INSERT INTO practices VALUES('p','en','제목',1,1,'p'),('unseen','en','미열람',1,2,'u');
	    INSERT INTO utterances VALUES('p',0,1,'arrive wait','도착 기다림',''),
	      ('p',1,0,'leave','떠나다',''),('unseen',0,1,'reach','도달','');
	    INSERT INTO usages VALUES('p',0,0,6,'arrive','arrive','a','도착'),
	      ('p',0,7,11,'wait','wait','e','기다리다'),
	      ('p',1,0,5,'leave','leave','b','떠나다'),
	      ('unseen',0,0,6,'depart','depart','d','출발');
	    INSERT INTO events VALUES
	      ('open','{"kind":"open","lang":"en","practiceId":"p","at":1,"progress":{"line":0}}',1),
	      ('repeat','{"kind":"repeat","lang":"en","practiceId":"p","at":2,"progress":{"line":0}}',2),
	      ('collect','{"kind":"collect","lang":"en","practiceId":"p","at":3,"wordId":"w","source":{"usage":{"sense":"a","lemma":"arrive"}}}',3),
	      ('grade','{"kind":"grade","lang":"en","at":4,"wordId":"w","rating":4}',4),
	      ('lookup','{"kind":"lookup","lang":"en","practiceId":"p","at":5,"source":{"usage":{"sense":"b","lemma":"leave"}}}',5),
	      ('collect2','{"kind":"collect","lang":"en","at":6,"wordId":"w2","source":{"usage":{"sense":"b","lemma":"leave"}}}',6),
	      ('grade2','{"kind":"grade","lang":"en","at":7,"wordId":"w2","rating":2}',7);`)
	if err != nil {
		t.Fatal(err)
	}
	c, err := curriculumFor(ctx, db, lex, "en")
	if err != nil {
		t.Fatal(err)
	}
	p := c.Learner
	if p.ExposedSenses != 3 || p.KnownSenses != 1 || p.DifficultSenses != 1 || p.UnratedSenses != 1 ||
		p.RatedSenses != 2 || p.KnownRatio != 0.5 || p.UnratedRatio != 1.0/3 || len(p.Categories) != 1 || p.Categories[0].Opened != 1 {
		t.Fatalf("unexpected learner profile: %+v", p)
	}
	if len(c.Candidates) != 1 || c.Candidates[0].Sense != "c" || !p.Reserved["d"] ||
		c.Candidates[0].PartOfSpeech != "verb" || c.Candidates[0].RegisterNote != "ordinary arrival" ||
		len(c.Contrasts) != 0 || p.Seen["c"] {
		t.Fatalf("unexpected candidates: %+v", c)
	}
	// The previously seen antonym must not be offered as a new contrast.
	if _, err := db.Exec("DELETE FROM events WHERE id IN ('lookup','collect2','grade2')"); err != nil {
		t.Fatal(err)
	}
	c, err = curriculumFor(ctx, db, lex, "en")
	if err != nil || len(c.Contrasts) != 1 || c.Contrasts[0].Sense != "b" ||
		c.Contrasts[0].PartOfSpeech != "verb" || c.Contrasts[0].RegisterNote != "departure contrast" {
		t.Fatalf("expected lexical contrast: %+v %v", c.Contrasts, err)
	}
	// A low rating in another direction remains evidence of difficulty until
	// that direction itself receives a newer successful rating.
	if _, err := db.Exec(`INSERT INTO events VALUES
	    ('production','{"kind":"grade","lang":"en","at":8,"wordId":"w","direction":"production","rating":1}',8)`); err != nil {
		t.Fatal(err)
	}
	c, err = curriculumFor(ctx, db, lex, "en")
	if err != nil || c.Learner.KnownSenses != 0 || c.Learner.DifficultSenses != 1 {
		t.Fatalf("directional difficulty: %+v %v", c.Learner, err)
	}
	if _, err := db.Exec(`INSERT INTO events VALUES
	    ('production-good','{"kind":"grade","lang":"en","at":9,"wordId":"w","direction":"production","rating":3}',9)`); err != nil {
		t.Fatal(err)
	}
	c, err = curriculumFor(ctx, db, lex, "en")
	if err != nil || c.Learner.KnownSenses != 1 || c.Learner.DifficultSenses != 0 {
		t.Fatalf("resolved directional difficulty: %+v %v", c.Learner, err)
	}
}

func TestCurriculumGuidanceIgnoresUnratedExposureCount(t *testing.T) {
	for _, rating := range []int{1, 4} {
		t.Run(fmt.Sprint(rating), func(t *testing.T) {
			ctx := t.Context()
			db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
			lex := lexicon(t)
			if _, err := db.Exec(`INSERT INTO events VALUES
			    ('collect',json_object('kind','collect','lang','en','at',1,'wordId','w',
			      'source',json_object('usage',json_object('sense','rail','lemma','train'))),1),
			    ('grade',json_object('kind','grade','lang','en','at',2,'wordId','w','rating',?),2)`, rating); err != nil {
				t.Fatal(err)
			}
			before, err := curriculumFor(ctx, db, lex, "en")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<100)
			    INSERT INTO events(id,payload,received_at)
			    SELECT 'lookup'||i,json_object('kind','lookup','lang','en','at',3,
			      'source',json_object('usage',json_object('sense','extra'||i,'lemma','extra'||i))),3 FROM n`); err != nil {
				t.Fatal(err)
			}
			after, err := curriculumFor(ctx, db, lex, "en")
			if err != nil || before.Guidance != after.Guidance ||
				before.Learner.KnownRatio != after.Learner.KnownRatio ||
				after.Learner.RatedSenses != 1 || after.Learner.UnratedSenses != 100 {
				t.Fatalf("unrated exposure changed guidance: before=%+v after=%+v err=%v", before, after, err)
			}
		})
	}
}

func TestLessonEvidence(t *testing.T) {
	ctx := t.Context()
	lex, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "lex.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer lex.Close()
	if _, err := lex.Exec(`CREATE TABLE senses(id TEXT PRIMARY KEY,lang TEXT,lemma TEXT,gloss TEXT,reading TEXT);
	    INSERT INTO senses VALUES('a','en','may','ask permission','');
	    CREATE TABLE usage_hints(sense TEXT PRIMARY KEY,part_of_speech TEXT,register_note TEXT,synset_example TEXT);
	    INSERT INTO usage_hints VALUES('a','modal','formal permission','May I leave?');`); err != nil {
		t.Fatal(err)
	}
	s, err := lessonEvidence(ctx, lex, "en", "a")
	if err != nil || s.Sense != "a" || s.Lemma != "may" || s.Gloss != "ask permission" ||
		s.PartOfSpeech != "modal" || s.RegisterNote != "formal permission" {
		t.Fatalf("unexpected evidence: %+v %v", s, err)
	}
	if _, err := lessonEvidence(ctx, lex, "ja", "a"); err == nil {
		t.Fatal("accepted a sense from another language")
	}
	if _, err := lex.Exec("DROP TABLE usage_hints"); err != nil {
		t.Fatal(err)
	}
	s, err = lessonEvidence(ctx, lex, "en", "a")
	if err != nil || s.Sense != "a" || s.PartOfSpeech != "" || s.RegisterNote != "" {
		t.Fatalf("unexpected legacy evidence: %+v %v", s, err)
	}
}

func TestCurriculumWithoutOptionalDictionaryTables(t *testing.T) {
	ctx := t.Context()
	db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
	lex, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "lex.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer lex.Close()
	if _, err := lex.Exec("CREATE TABLE senses(id TEXT,lang TEXT,lemma TEXT,gloss TEXT)"); err != nil {
		t.Fatal(err)
	}
	c, err := curriculumFor(ctx, db, lex, "en")
	if err != nil || c.Learner.ExposedSenses != 0 || len(c.Candidates) != 0 || c.Guidance == "" {
		t.Fatalf("minimal dictionary: %+v %v", c, err)
	}
}

// Set STUDY_TEST_LEXICON to exercise the actual pipeline artifact read-only.
func TestCurriculumPipelineLexicon(t *testing.T) {
	path := os.Getenv("STUDY_TEST_LEXICON")
	if path == "" {
		t.Skip("STUDY_TEST_LEXICON not set")
	}
	ctx := t.Context()
	lex, err := database.OpenLexicon(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer lex.Close()
	db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
	for _, lang := range []string{"en", "ja"} {
		c, err := curriculumFor(ctx, db, lex, lang)
		if err != nil || len(c.Candidates) != 0 {
			t.Fatalf("%s cold start: %+v %v", lang, c, err)
		}
		term := map[string]string{"en": "borrow", "ja": "選ぶ"}[lang]
		var anchor curriculumSense
		if err := lex.QueryRowContext(ctx, "SELECT id,lemma FROM senses WHERE lang=? AND lemma=? ORDER BY id LIMIT 1", lang, term).
			Scan(&anchor.Sense, &anchor.Lemma); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO events(id,payload,received_at) VALUES(?,?,?)`,
			"lookup-"+lang, `{"kind":"lookup","lang":"`+lang+`","at":1,"source":{"usage":{"sense":"`+anchor.Sense+`","lemma":"`+anchor.Lemma+`"}}}`, 1); err != nil {
			t.Fatal(err)
		}
		c, err = curriculumFor(ctx, db, lex, lang)
		if err != nil || c.Learner.ExposedSenses != 1 || len(c.Candidates) == 0 {
			t.Fatalf("%s neighborhood: %+v %v", lang, c, err)
		}
		for _, candidate := range append(c.Candidates, c.Contrasts...) {
			if candidate.Sense == anchor.Sense || candidate.Anchor != anchor.Sense {
				t.Fatalf("%s invalid neighborhood: %+v", lang, candidate)
			}
		}
	}
}

func TestRankedCurriculumSharesWindowAcrossAnchorsAndDefinitions(t *testing.T) {
	pool := map[string]curriculumSense{
		"a": {Sense: "a", Anchor: "one", Gloss: "resolve", Score: 1},
		"b": {Sense: "b", Anchor: "one", Gloss: "resolve", Score: 1},
		"c": {Sense: "c", Anchor: "one", Gloss: "explain", Score: 0.98},
		"d": {Sense: "d", Anchor: "two", Gloss: "travel", Score: 0.95},
		"e": {Sense: "e", Anchor: "two", Gloss: "travel", PartOfSpeech: "noun", Score: 0.9},
	}
	got := rankedCurriculum(pool, 4)
	if len(got) != 4 || got[0].Sense != "a" || got[1].Sense != "d" || got[2].Sense != "c" || got[3].Sense != "e" {
		t.Fatal(got)
	}
	if len(pool) != 5 || len(rankedCurriculum(pool, 2)) != 2 {
		t.Fatal("planning changed dictionary pool or exceeded limit")
	}
}

func TestCurriculumExcludesAntonymsAcrossAnchors(t *testing.T) {
	ctx := t.Context()
	db := studyDB(t, filepath.Join(t.TempDir(), "study.db"))
	lex, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "lex.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer lex.Close()
	if _, err := lex.Exec(`CREATE TABLE senses(id TEXT,lang TEXT,lemma TEXT,gloss TEXT);
	    CREATE TABLE relations(source TEXT,target TEXT,kind TEXT,score REAL);
	    INSERT INTO senses VALUES
	      ('a','en','open','make accessible'),('x','en','begin','start'),
	      ('b','en','close','shut'),('c','en','start','begin');
	    INSERT INTO relations VALUES
	      ('a','b','antonym',1),('a','b','embedding',0.95),
	      ('x','b','embedding',0.99),('x','b','related',1),
	      ('x','c','synonym',1);`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO events VALUES
	    ('a','{"kind":"lookup","lang":"en","at":1,"source":{"usage":{"sense":"a","lemma":"open"}}}',1),
	    ('x','{"kind":"lookup","lang":"en","at":2,"source":{"usage":{"sense":"x","lemma":"begin"}}}',2);`); err != nil {
		t.Fatal(err)
	}
	c, err := curriculumFor(ctx, db, lex, "en")
	if err != nil || len(c.Candidates) != 1 || c.Candidates[0].Sense != "c" ||
		len(c.Contrasts) != 1 || c.Contrasts[0].Sense != "b" || c.Contrasts[0].Anchor != "a" {
		t.Fatalf("unexpected suggestions: %+v %v", c, err)
	}
}

func TestCurriculumPipelineAntonymOverlap(t *testing.T) {
	path := os.Getenv("STUDY_TEST_LEXICON")
	if path == "" {
		t.Skip("STUDY_TEST_LEXICON not set")
	}
	ctx := t.Context()
	lex, err := database.OpenLexicon(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer lex.Close()
	var source, target string
	if err := lex.QueryRowContext(ctx, `SELECT a.source,a.target FROM relations a
	    JOIN relations e ON e.source=a.source AND e.target=a.target AND e.kind='embedding'
	    JOIN senses s ON s.id=a.source JOIN senses t ON t.id=a.target
	    WHERE a.kind='antonym' AND s.lang='ja' AND s.lemma='蓋を開ける' AND t.lemma='蓋を閉める'
	    LIMIT 1`).Scan(&source, &target); err != nil {
		t.Fatal(err)
	}
	neighbors, err := database.LearnerNeighbors(ctx, lex, "ja", database.LearnerProfile{
		Anchors: []database.LearnerSense{{Sense: source}},
	})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, n := range neighbors {
		if n.Sense != target {
			continue
		}
		if n.Relation != "antonym" {
			t.Fatalf("antonym offered as ordinary neighbor: %+v", n)
		}
		found = true
	}
	if !found {
		t.Fatal("explicit antonym missing from contrast suggestions")
	}
}
