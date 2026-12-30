-- Zero keeps historical launch records intact. Older seats remain traceable by Range.
ALTER TABLE attempts ADD COLUMN simulation_id bigint NOT NULL DEFAULT 0;
CREATE UNIQUE INDEX attempts_simulation_action ON attempts(simulation_id,person_id,action) WHERE simulation_id <> 0;

CREATE TABLE simulation_help (
 simulation_id bigint NOT NULL,
 person_id bigint NOT NULL,
 task text NOT NULL,
 requested timestamptz NOT NULL,
 acknowledged timestamptz,
 resolved timestamptz,
 PRIMARY KEY(simulation_id,person_id),
 FOREIGN KEY(simulation_id,person_id) REFERENCES simulation_seats ON DELETE CASCADE
);
ALTER TABLE simulation_seats ADD COLUMN feedback text NOT NULL DEFAULT '';
ALTER TABLE simulation_seats ADD COLUMN reviewed_at timestamptz;

-- A failed comparison is different from a measured zero.
ALTER TABLE attempts ADD COLUMN incomplete boolean NOT NULL DEFAULT false;
