-- These keys belong to one publication. Public sense IDs remain stable across builds.
CREATE TABLE sense_keys(
    key INTEGER PRIMARY KEY,
    id TEXT UNIQUE NOT NULL REFERENCES senses(id)
);
CREATE TABLE relation_kinds(key INTEGER PRIMARY KEY, name TEXT UNIQUE NOT NULL);
INSERT INTO sense_keys(id) SELECT id FROM main.senses ORDER BY id;
INSERT INTO relation_kinds(name) SELECT DISTINCT kind FROM main.relations ORDER BY kind;

CREATE TABLE edges(
    source INTEGER NOT NULL REFERENCES sense_keys(key),
    kind INTEGER NOT NULL REFERENCES relation_kinds(key),
    target INTEGER NOT NULL REFERENCES sense_keys(key) CHECK(target<>source),
    -- Scaling by 2^24 is exact. NUMERIC stores integral values as compact
    -- integers and retains a REAL for smaller steps without rounding.
    score_scaled NUMERIC NOT NULL CHECK(score_scaled BETWEEN -16777216 AND 16777216),
    PRIMARY KEY(source,kind,target)
) WITHOUT ROWID;

-- An unmapped ID must fail NOT NULL instead of losing the row in an inner join.
INSERT INTO edges
SELECT src.key,k.key,dst.key,r.score * 16777216.0
FROM main.relations r
LEFT JOIN sense_keys src ON src.id=r.source
LEFT JOIN relation_kinds k ON k.name=r.kind
LEFT JOIN sense_keys dst ON dst.id=r.target;
DROP TABLE main.relations;

-- Keep the source as the outer loop so checking all neighbors in source order
-- needs no global sort of the graph.
CREATE VIEW relations(source,target,kind,score) AS
SELECT src.id,dst.id,k.name,e.score_scaled / 16777216.0
FROM sense_keys src CROSS JOIN edges e ON e.source=src.key
JOIN sense_keys dst ON dst.key=e.target
JOIN relation_kinds k ON k.key=e.kind;

CREATE TABLE aliases(
    lemma TEXT NOT NULL, reading TEXT NOT NULL,
    sense INTEGER NOT NULL REFERENCES sense_keys(key), ordinal INTEGER NOT NULL,
    PRIMARY KEY(lemma,reading,sense)
) WITHOUT ROWID;

INSERT INTO aliases
SELECT f.lemma,f.reading,s.key,f.ordinal
FROM main.forms f LEFT JOIN sense_keys s ON s.id=f.sense;
DROP TABLE main.forms;

CREATE VIEW forms(lemma,reading,sense,ordinal) AS
SELECT a.lemma,a.reading,s.id,a.ordinal
FROM aliases a JOIN sense_keys s ON s.key=a.sense;
