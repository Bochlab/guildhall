-- Existing grades have no reliable release date. Keep those dates unknown.
ALTER TABLE campaign_portfolios ADD COLUMN released_at timestamptz;
