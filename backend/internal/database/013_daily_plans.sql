-- +goose Up
CREATE TABLE daily_plans (
    lang TEXT NOT NULL CHECK(lang IN ('en','ja')),
    day TEXT NOT NULL CHECK(length(day)=10),
    daily INTEGER NOT NULL CHECK(daily BETWEEN 0 AND 10),
    unread_limit INTEGER NOT NULL CHECK(unread_limit BETWEEN 1 AND 100),
    assignments TEXT NOT NULL CHECK(json_valid(assignments) AND json_type(assignments)='array'
        AND json_array_length(assignments)<=daily),
    slot INTEGER NOT NULL DEFAULT 0 CHECK(slot BETWEEN 0 AND json_array_length(assignments)),
    published INTEGER NOT NULL DEFAULT 0 CHECK(published BETWEEN 0 AND slot),
    failures INTEGER NOT NULL DEFAULT 0 CHECK(failures IN (0,1)),
    PRIMARY KEY(lang, day)
);

-- +goose Down
DROP TABLE daily_plans;
