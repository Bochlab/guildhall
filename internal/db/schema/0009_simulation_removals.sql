-- The audit has a retention limit. Keep the terminal observation with the seat.
CREATE TABLE simulation_removals (
    simulation_id bigint NOT NULL,
    person_id bigint NOT NULL,
    range_id bigint PRIMARY KEY,
    observation text NOT NULL,
    FOREIGN KEY (simulation_id, person_id) REFERENCES simulation_seats ON DELETE CASCADE
);

-- Older runs can have an observation in the audit. Without one, report unknown.
INSERT INTO simulation_removals (simulation_id, person_id, range_id, observation)
SELECT z.simulation_id, z.person_id, z.last_range, a.action
FROM simulation_seats z JOIN audit_events a ON a.target = 'range:' || CAST(z.last_range AS text)
WHERE z.last_range <> 0 AND z.range_id IS NULL AND a.outcome = 'ok'
AND a.action IN ('range.destroyed','range.found_absent','range.not_ours','range.destroy_cancelled');
