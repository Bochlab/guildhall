-- Whether a participant of a Simulation is shown who watches their screen, as before. Whoever takes control or connects is
-- always shown.
ALTER TABLE settings ADD COLUMN watchers_shown boolean NOT NULL DEFAULT true;
