-- A request routes the Forge queue. It never grants permission to approve.
CREATE TABLE release_reviewers (
    release_id bigint PRIMARY KEY REFERENCES releases ON DELETE CASCADE,
    person_id bigint NOT NULL REFERENCES people ON DELETE CASCADE
);
CREATE INDEX release_reviewers_person ON release_reviewers (person_id);
