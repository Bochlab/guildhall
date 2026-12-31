-- Job scheduling is quiet. Keep only changes a watching instructor needs.
ALTER TABLE simulation_seats ADD COLUMN retry_at timestamptz;
ALTER TABLE simulation_seats ADD COLUMN removal_stalled boolean NOT NULL DEFAULT false;

UPDATE simulation_seats SET
    retry_at = (SELECT j.run_at FROM jobs j WHERE j.kind = 'destroy' AND j.target = simulation_seats.range_id AND j.error <> ''),
    removal_stalled = NOT EXISTS (SELECT 1 FROM jobs j WHERE j.kind = 'destroy' AND j.target = simulation_seats.range_id)
WHERE range_id IN (SELECT id FROM ranges WHERE state = 'destroying');
