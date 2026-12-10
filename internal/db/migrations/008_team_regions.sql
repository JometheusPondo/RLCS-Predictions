-- 008_team_regions.sql
-- Each team's home region ("EU", "NA", "SAM", "MENA", ...), read from the
-- event sheet's team id alongside the seed. Prediction Insights uses it to
-- group international matches by region pairing. "" when unknown.
ALTER TABLE team_seeds ADD COLUMN region TEXT NOT NULL DEFAULT '';
