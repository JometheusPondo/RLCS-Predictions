package db

import (
	"context"
	"strings"

	"github.com/jometheuspondo/rlcs-predictions/internal/models"
)

// =============================================================================
// Team seeds and the lock-time higher-seed auto-pick
// =============================================================================

// autoPickExcludedIDs never receive an automatic pick: the two backstage
// accounts, the benchmark accounts (The Coin, Chat), and Lief.
var autoPickExcludedIDs = []string{models.AdminID, models.OwnerID, "the-coin", "chat", "lief"}

// autoPickExcludedNames backs up the id list by display name (compared
// lowercased), so an account created under a different slug is still skipped.
var autoPickExcludedNames = []string{"the coin", "coin", "chat", "lief"}

// ReplaceTeamSeeds swaps the event's whole seed list for seeds (team name →
// seed and region). Only the live event can be written; an empty map is
// ignored so a blank sheet read never wipes good seeds.
func (db *DB) ReplaceTeamSeeds(ctx context.Context, tournamentID int, seeds map[string]models.TeamSeed) error {
	if len(seeds) == 0 {
		return nil
	}

	var active bool
	if err := db.QueryRowContext(ctx, `SELECT is_active FROM tournaments WHERE id = ?`, tournamentID).Scan(&active); err != nil {
		return err
	}
	if !active {
		return ErrEventReadOnly
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM team_seeds WHERE tournament_id = ?`, tournamentID); err != nil {
		return err
	}
	for team, info := range seeds {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO team_seeds (tournament_id, team_name, seed, region) VALUES (?, ?, ?, ?)`,
			tournamentID, team, info.Seed, info.Region,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// AutoPickHigherSeed gives every participant without a pick on a locked match
// the higher seed (lower seed number), marked auto_picked = 1. It skips the
// excluded accounts, matches with an unresolved or unseeded side, and equal
// seeds. Existing picks are never touched, so running it every sync is safe.
// Archived events are refused. Returns how many picks it added.
func (db *EventStore) AutoPickHigherSeed(ctx context.Context) (int, error) {
	if err := db.requireActive(ctx); err != nil {
		return 0, err
	}
	matches, err := db.ListMatches(ctx)
	if err != nil {
		return 0, err
	}

	excluded := make([]any, 0, len(autoPickExcludedIDs)+len(autoPickExcludedNames))
	for _, id := range autoPickExcludedIDs {
		excluded = append(excluded, id)
	}
	for _, name := range autoPickExcludedNames {
		excluded = append(excluded, name)
	}
	insert := `
		INSERT INTO predictions (participant_id, match_id, pick, auto_picked)
		SELECT p.id, ?, ?, 1
		FROM participants p
		WHERE p.id NOT IN (` + placeholders(len(autoPickExcludedIDs)) + `)
		  AND lower(trim(p.display_name)) NOT IN (` + placeholders(len(autoPickExcludedNames)) + `)
		ON CONFLICT(participant_id, match_id) DO NOTHING
	`

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	added := 0
	for _, m := range matches {
		pick, ok := higherSeedSide(m)
		if !ok {
			continue
		}
		args := append([]any{m.ID, pick}, excluded...)
		res, err := tx.ExecContext(ctx, insert, args...)
		if err != nil {
			return 0, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, err
		}
		added += int(n)
	}
	return added, tx.Commit()
}

// higherSeedSide returns the side to auto-pick on a locked match with two
// real, differently seeded teams.
func higherSeedSide(m models.Match) (string, bool) {
	if !m.Locked || m.TeamA == "" || m.TeamB == "" || m.PlaceholderA != nil || m.PlaceholderB != nil {
		return "", false
	}
	if m.SeedA == nil || m.SeedB == nil || *m.SeedA == *m.SeedB {
		return "", false
	}

	if *m.SeedA < *m.SeedB {
		return models.PickA, true
	}
	return models.PickB, true
}

// placeholders returns "?, ?, ..." with n markers.
func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}
