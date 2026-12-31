-- The category a Work Role is listed under, in an Organization's own words. Empty lists it under the Organization or team
-- that has it, as before.
ALTER TABLE work_roles ADD COLUMN category text NOT NULL DEFAULT '';
-- A qualification is a Work Role, or a certification that stands beside it and has no proficiency levels.
ALTER TABLE work_roles ADD COLUMN kind text NOT NULL DEFAULT 'role' CHECK (kind IN ('role', 'certification'));
