-- Revisions are new rows. Already scheduled runs keep their original reference.
ALTER TABLE scenarios ADD COLUMN previous bigint NOT NULL DEFAULT 0;
ALTER TABLE scenarios ADD COLUMN minutes integer NOT NULL DEFAULT 0;
ALTER TABLE scenarios ADD COLUMN rules text NOT NULL DEFAULT '';
ALTER TABLE scenarios ADD COLUMN resources text NOT NULL DEFAULT '';
ALTER TABLE scenarios ADD COLUMN guide text NOT NULL DEFAULT '';
