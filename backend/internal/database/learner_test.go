package database

import (
	"path/filepath"
	"testing"
)

func TestLearnerRatingsAreIndependentOfExposure(t *testing.T) {
	ctx := t.Context()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "study.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`INSERT INTO events VALUES
	    ('c1',json_object('kind','collect','lang','en','at',1,'wordId','w1',
	      'source',json_object('usage',json_object('sense','one','lemma','one'))),1),
	    ('c2',json_object('kind','collect','lang','en','at',2,'wordId','w2',
	      'source',json_object('usage',json_object('sense','two','lemma','two'))),2),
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
	if before.RatedSenses != 2 || before.KnownSenses != 1 || before.DifficultSenses != 1 ||
		before.KnownRatio != 0.5 || after.RatedSenses != before.RatedSenses ||
		after.KnownRatio != before.KnownRatio || after.DifficultSenses != before.DifficultSenses ||
		after.ExposedSenses != 102 || after.UnratedSenses != 100 || after.UnratedRatio != 100.0/102 {
		t.Fatalf("unexpected profiles: before=%+v after=%+v", before, after)
	}
}
