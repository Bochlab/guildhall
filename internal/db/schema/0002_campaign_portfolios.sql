CREATE TABLE campaign_rubrics (
    assignment_id bigint PRIMARY KEY REFERENCES assignments ON DELETE CASCADE,
    rubric text NOT NULL
);

CREATE TABLE campaign_portfolios (
    assignment_id bigint NOT NULL REFERENCES campaign_rubrics ON DELETE CASCADE,
    person_id bigint NOT NULL REFERENCES people ON DELETE CASCADE,
    revision integer NOT NULL CHECK (revision > 0),
    submission text NOT NULL,
    mark text NOT NULL,
    previous_mark text NOT NULL,
    shared_feedback text NOT NULL,
    PRIMARY KEY (assignment_id, person_id)
);
CREATE INDEX campaign_portfolios_person ON campaign_portfolios (person_id);
