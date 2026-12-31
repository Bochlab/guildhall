-- Keep one invitation. A move back to the original instant must still invalidate an old review.
ALTER TABLE simulations ADD COLUMN schedule_revision bigint NOT NULL DEFAULT 0;
ALTER TABLE simulations ADD COLUMN previous_start timestamptz;
ALTER TABLE simulations ADD COLUMN cancelled boolean NOT NULL DEFAULT false CHECK (NOT cancelled OR state = 'ended');
