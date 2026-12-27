package learner

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/database"
)

func TestLearnerExposureIgnoresGrades(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`INSERT INTO events VALUES
	    ('c1',json_object('kind','collect','lang','en','at',1,'wordId','w1',
	      'source',json_object('usage',json_object('sense','one','lemma','one'))),1),
	    ('c2',json_object('kind','collect','lang','en','at',2,'wordId','w2',
	      'source',json_object('usage',json_object('sense','two','lemma','two'))),2),
	    ('m1',json_object('kind','collect','lang','en','at',3,
          'source',json_object('usage',json_object('sense','manual:one:0','lemma','one'))),3),
        ('m2',json_object('kind','collect','lang','en','at',4,
          'source',json_object('usage',json_object('sense','manual:one:1','lemma','one'))),4),
        ('g1',json_object('kind','grade','lang','en','at',3,'wordId','w1','direction','recognition','rating',4),3),
	    ('g2',json_object('kind','grade','lang','en','at',4,'wordId','w2','direction','recognition','rating',4),4),
	    ('g3',json_object('kind','grade','lang','en','at',5,'wordId','w2','direction','production','rating',1),5);`)
	if err != nil {
		t.Fatal(err)
	}
	before, err := LearnerForGeneration(ctx, db, "en")
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<100)
	    INSERT INTO events(id,payload,received_at)
	    SELECT 'lookup'||i,json_object('kind','lookup','lang','en','at',6,
	      'source',json_object('usage',json_object('sense','extra'||i,'lemma','extra'||i))),6 FROM n`)
	if err != nil {
		t.Fatal(err)
	}
	after, err := LearnerForGeneration(ctx, db, "en")
	if err != nil {
		t.Fatal(err)
	}
	if before.ExposedSenses != 2 || after.ExposedSenses != 102 ||
		!before.Seen["one"] || !before.Seen["two"] || len(after.Anchors) != 8 {
		t.Fatalf("unexpected profiles: before=%+v after=%+v", before, after)
	}
	if _, err := db.Exec("DELETE FROM events WHERE kind='grade'"); err != nil {
		t.Fatal(err)
	}
	withoutGrades, err := LearnerForGeneration(ctx, db, "en")
	if err != nil || !reflect.DeepEqual(after, withoutGrades) {
		t.Fatalf("grades affected exposure: %+v %+v %v", after, withoutGrades, err)
	}
}

func TestLearnerReservesOnlyFocusedStockSenses(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "study.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`INSERT INTO situations VALUES(1,'일상','일상 대화');
	    INSERT INTO practices VALUES('p','en','제목',1,1,'p');
	    INSERT INTO utterances VALUES('p',0,1,'train leaves','기차가 떠난다','');
	    INSERT INTO usages VALUES('p',0,0,5,'train','train','rail','기차'),
	      ('p',0,6,12,'leaves','leave','depart','떠나다');
	    INSERT INTO practice_tasks VALUES('p','{"focusSenses":["rail"]}');`)
	if err != nil {
		t.Fatal(err)
	}
	p, err := LearnerForGeneration(ctx, db, "en")
	if err != nil || !p.Reserved["rail"] || p.Reserved["depart"] {
		t.Fatalf("unexpected reserved senses: %+v %v", p.Reserved, err)
	}
}
