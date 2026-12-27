-- +goose Up
-- A v13 plan advanced slot even for discarded drafts. Keep the exact
-- publication count and let a pending job resume before retrying the gaps.
UPDATE pending_reviews AS r
SET payload=json_set(r.payload,'$.slot',p.published)
FROM daily_plans AS p
WHERE p.lang=r.lang AND p.day=json_extract(r.payload,'$.day')
    AND p.slot=json_extract(r.payload,'$.slot') AND p.slot>p.published;

-- Recover the completed prefix from today's published categories. Old plans
-- didn't store the successful indices. Use stable plan order to break ties.
WITH attempted AS (
    SELECT p.lang,p.day,j.key,
        row_number() OVER (
            PARTITION BY p.lang,p.day,json_extract(j.value,'$.category') ORDER BY j.key
        ) AS occurrence,
        (
            SELECT count(*) FROM practices pr
            JOIN practice_tasks t ON t.practice=pr.id
            JOIN situations s ON s.id=pr.situation
            WHERE pr.lang=p.lang AND date(pr.created_at/1000,'unixepoch','localtime')=p.day
              AND s.category=json_extract(j.value,'$.category')
        ) AS category_publications
    FROM daily_plans p,json_each(p.assignments) j
    WHERE p.slot>p.published AND j.key<p.slot
      AND p.day=(SELECT max(day) FROM daily_plans WHERE lang=p.lang)
), ranked AS (
    -- A single publication can satisfy only one occurrence of the category.
    SELECT lang,day,key,row_number() OVER (
        PARTITION BY lang,day ORDER BY (occurrence<=category_publications) DESC,key
    ) AS rank
    FROM attempted
)
UPDATE daily_plans AS p
SET assignments=(
    SELECT json_group_array(j.value ORDER BY
        CASE WHEN a.rank<=p.published THEN 0 WHEN j.key>=p.slot THEN 1 ELSE 2 END, j.key)
    FROM json_each(p.assignments) j
    LEFT JOIN ranked a ON a.lang=p.lang AND a.day=p.day AND a.key=j.key
)
WHERE p.slot>p.published AND p.day=(SELECT max(day) FROM daily_plans WHERE lang=p.lang);

-- Retain the old slot column's CHECK against the frozen assignment count.
UPDATE daily_plans SET slot=published WHERE slot<>published;
ALTER TABLE daily_plans DROP COLUMN published;
ALTER TABLE daily_plans RENAME COLUMN slot TO published;

-- +goose Down
ALTER TABLE daily_plans RENAME COLUMN published TO slot;
ALTER TABLE daily_plans ADD COLUMN published INTEGER NOT NULL DEFAULT 0 CHECK(published BETWEEN 0 AND slot);
UPDATE daily_plans SET published=slot;
