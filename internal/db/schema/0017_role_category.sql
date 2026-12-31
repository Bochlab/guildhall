-- The category a Work Role is listed under, in an Organization's own words. Empty lists it under the Organization or team
-- that has it, as before.
ALTER TABLE work_roles ADD COLUMN category text NOT NULL DEFAULT '';
