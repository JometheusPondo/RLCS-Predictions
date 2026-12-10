package db

import (
	"context"

	"github.com/jometheuspondo/rlcs-predictions/internal/insights"
	"github.com/jometheuspondo/rlcs-predictions/internal/models"
)

// =============================================================================
// Prediction Insights
// =============================================================================

// Insights returns the event's per-participant pick tendencies over its locked
// matches (see package insights). The admin and owner accounts are excluded.
func (db *EventStore) Insights(ctx context.Context) ([]insights.Participant, error) {
	matches, err := db.ListMatches(ctx)
	if err != nil {
		return nil, err
	}

	picks, err := db.insightPicks(ctx)
	if err != nil {
		return nil, err
	}

	regions, err := db.teamRegions(ctx)
	if err != nil {
		return nil, err
	}

	return insights.Compute(matches, picks, regions), nil
}

// insightPicks returns every non-admin, non-owner pick on the event's matches.
func (db *EventStore) insightPicks(ctx context.Context) ([]insights.PickRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT p.participant_id, pa.display_name, p.match_id, p.pick, p.auto_picked
		FROM predictions p
		JOIN participants pa ON pa.id = p.participant_id
		JOIN matches m ON m.id = p.match_id
		JOIN rounds r ON r.id = m.round_id
		WHERE p.participant_id NOT IN (?, ?) AND r.tournament_id = ?`,
		models.AdminID, models.OwnerID, db.tournamentID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]insights.PickRow, 0)
	for rows.Next() {
		var r insights.PickRow
		if err := rows.Scan(&r.ParticipantID, &r.DisplayName, &r.MatchID, &r.Pick, &r.AutoPicked); err != nil {
			return nil, err
		}
		r.Benchmark = nonStandardParticipants[r.ParticipantID]
		out = append(out, r)
	}
	return out, rows.Err()
}

// teamRegions returns team name → region for the event's teams with a known
// region.
func (db *EventStore) teamRegions(ctx context.Context) (map[string]string, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT team_name, region FROM team_seeds WHERE tournament_id = ? AND region != ''`,
		db.tournamentID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]string)
	for rows.Next() {
		var team, region string
		if err := rows.Scan(&team, &region); err != nil {
			return nil, err
		}
		out[team] = region
	}
	return out, rows.Err()
}
