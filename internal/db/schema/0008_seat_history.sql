-- Keep previous equipment linked to the seat for results, never for access.
CREATE TABLE simulation_prior_ranges (
    simulation_id bigint NOT NULL,
    person_id bigint NOT NULL,
    range_id bigint PRIMARY KEY,
    FOREIGN KEY (simulation_id, person_id) REFERENCES simulation_seats ON DELETE CASCADE
);
CREATE INDEX simulation_prior_seat ON simulation_prior_ranges (simulation_id, person_id);
