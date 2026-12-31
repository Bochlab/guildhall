-- Who may run a Simulation, and whether a participant may use their seat now. Everything is added.

-- run_by says who may run it besides the people named in simulation_staff: nobody ('named'), the Instructors of a Class
-- ('class'), the trainers of a Work Role ('role') or every Instructor ('instructors'). instructor_id only says who leads.
ALTER TABLE simulations ADD COLUMN run_by text NOT NULL DEFAULT 'named' CHECK (run_by IN ('named', 'class', 'role', 'instructors'));
ALTER TABLE simulations ADD COLUMN class_id bigint REFERENCES classes ON DELETE SET NULL;
ALTER TABLE simulations ADD COLUMN work_role_id bigint REFERENCES work_roles ON DELETE SET NULL;
CREATE INDEX simulations_class ON simulations (class_id);
CREATE INDEX simulations_work_role ON simulations (work_role_id);

-- The Instructors who may run it by name.
CREATE TABLE simulation_staff (
    simulation_id bigint NOT NULL REFERENCES simulations ON DELETE CASCADE,
    person_id bigint NOT NULL REFERENCES people ON DELETE CASCADE,
    PRIMARY KEY (simulation_id, person_id)
);
CREATE INDEX simulation_staff_person ON simulation_staff (person_id);

-- What was scheduled before stays with its own Instructor, as it was: nobody else gains it.
INSERT INTO simulation_staff (simulation_id, person_id) SELECT id, instructor_id FROM simulations WHERE instructor_id IS NOT NULL;

-- 'suspended' closes the seat for now, and 'removed' takes the person out of the Simulation. Neither touches the Range or a
-- result.
ALTER TABLE simulation_seats ADD COLUMN access text NOT NULL DEFAULT 'open' CHECK (access IN ('open', 'suspended', 'removed'));
