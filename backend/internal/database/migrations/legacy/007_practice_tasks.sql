-- +goose Up
-- Published task descriptions outlive the bounded generation log.
CREATE TABLE practice_tasks (
    practice TEXT PRIMARY KEY REFERENCES practices(id) ON DELETE CASCADE,
    payload TEXT NOT NULL CHECK (json_valid(payload))
);
-- Only retain scenes tied to a real practice in the same language. A later
-- record for the same practice supersedes earlier copies of its scene.
INSERT INTO practice_tasks(practice,payload)
SELECT practice,payload FROM (
    SELECT p.id practice,h.payload,
           row_number() OVER (PARTITION BY p.id ORDER BY h.id DESC) rn
    FROM generation_history h JOIN practices p
      ON p.id=CASE WHEN json_valid(h.payload) THEN json_extract(h.payload,'$.practiceId') END
     AND p.lang=h.lang
    WHERE h.stage='published_scene' AND h.truncated=0
) WHERE rn=1;

-- +goose Down
DROP TABLE practice_tasks;
