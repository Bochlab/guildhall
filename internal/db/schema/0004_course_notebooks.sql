CREATE TABLE course_notebooks (
    course_id bigint NOT NULL REFERENCES courses ON DELETE CASCADE,
    person_id bigint NOT NULL REFERENCES people ON DELETE CASCADE,
    revision bigint NOT NULL CHECK (revision > 0),
    notes text NOT NULL,
    report text NOT NULL,
    PRIMARY KEY (course_id, person_id)
);
CREATE INDEX course_notebooks_person ON course_notebooks (person_id);
