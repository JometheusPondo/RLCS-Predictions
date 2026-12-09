-- 007_team_seeds.sql
-- Tournament seed per team, per event, refreshed from the event's sheet on
-- every sync. Match cards show it, and the lock-time auto-pick uses it.
CREATE TABLE team_seeds (
    tournament_id INTEGER NOT NULL REFERENCES tournaments(id) ON DELETE CASCADE,
    team_name     TEXT NOT NULL,
    seed          INTEGER NOT NULL,
    PRIMARY KEY (tournament_id, team_name)
);

-- 1 when the server filled the pick in at lock time (higher seed), 0 when the
-- participant made it. Kept so automatic picks can be told apart later.
ALTER TABLE predictions ADD COLUMN auto_picked INTEGER NOT NULL DEFAULT 0;
