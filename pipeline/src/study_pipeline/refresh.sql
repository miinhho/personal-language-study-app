-- Work only on a private copy of the last verified publication.
BEGIN;
INSERT INTO main.senses(public_id,lang,lemma,gloss,reading)
SELECT public_id,lang,lemma,gloss,reading FROM fresh.senses WHERE true
ON CONFLICT(public_id) DO NOTHING;

CREATE TEMP TABLE incoming(id INTEGER PRIMARY KEY, local INTEGER NOT NULL UNIQUE);
INSERT INTO incoming
SELECT f.id,s.id FROM fresh.senses f JOIN main.senses s USING(public_id);

DELETE FROM main.forms AS f WHERE sense IN (SELECT local FROM incoming)
AND NOT EXISTS (
    SELECT 1 FROM fresh.forms n JOIN incoming i ON n.sense=i.id
    WHERE n.lemma=f.lemma AND n.reading=f.reading AND i.local=f.sense
);
INSERT INTO main.forms
SELECT f.lemma,f.reading,i.local,f.ordinal FROM fresh.forms f JOIN incoming i ON f.sense=i.id WHERE true
ON CONFLICT(lemma,reading,sense) DO UPDATE SET ordinal=excluded.ordinal
WHERE forms.ordinal<>excluded.ordinal;

INSERT INTO main.usage_hints
SELECT i.local,h.part_of_speech,h.register_note,h.synset_example
FROM fresh.usage_hints h JOIN incoming i ON h.sense=i.id WHERE true
ON CONFLICT(sense) DO UPDATE SET
    part_of_speech=excluded.part_of_speech,register_note=excluded.register_note,
    synset_example=excluded.synset_example
WHERE (part_of_speech,register_note,synset_example)<>
      (excluded.part_of_speech,excluded.register_note,excluded.synset_example);

INSERT OR IGNORE INTO main.relation_kinds(name) SELECT name FROM fresh.relation_kinds;
CREATE TEMP TABLE links(
    source INTEGER, target INTEGER, kind INTEGER, score_scaled NUMERIC,
    PRIMARY KEY(source,kind,target)
) WITHOUT ROWID;
INSERT INTO links
SELECT a.local,b.local,k.id,r.score_scaled FROM fresh.relations r
JOIN incoming a ON a.id=r.source JOIN incoming b ON b.id=r.target
JOIN fresh.relation_kinds n ON n.id=r.kind JOIN main.relation_kinds k ON k.name=n.name;
DELETE FROM main.relations AS r WHERE source IN (SELECT local FROM incoming)
AND kind IN (SELECT id FROM main.relation_kinds WHERE name<>'embedding')
AND NOT EXISTS (SELECT 1 FROM links l WHERE (l.source,l.kind,l.target)=(r.source,r.kind,r.target));
INSERT INTO main.relations SELECT * FROM links WHERE true
ON CONFLICT(source,kind,target) DO UPDATE SET score_scaled=excluded.score_scaled
WHERE relations.score_scaled<>excluded.score_scaled;
DROP TABLE links;
DROP TABLE incoming;
