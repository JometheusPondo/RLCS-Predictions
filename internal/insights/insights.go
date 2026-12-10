// Package insights computes the per-participant pick tendencies shown on the
// Prediction Insights page. It is pure — no DB, no IO — like package scoring.
//
// Only LOCKED matches count, and a participant's automatic (higher-seed) picks
// are left out of their own numbers because they were not real choices.
//
// An underdog pick uses the scoring rule exactly: the side was picked by at
// most scoring.UnderdogMaxHumanPicks humans. The tally that decides it is the
// same one scoring uses (every non-benchmark pick, automatic ones included),
// so a correct underdog pick here is exactly a pick that earned the bonus.
package insights

import (
	"sort"

	"github.com/jometheuspondo/rlcs-predictions/internal/models"
	"github.com/jometheuspondo/rlcs-predictions/internal/scoring"
)

// PickRow is one participant's pick on one match of the event.
type PickRow struct {
	ParticipantID string
	DisplayName   string
	MatchID       string
	Pick          string // models.PickA / models.PickB
	AutoPicked    bool   // filled in by the server at lock time
	Benchmark     bool   // The Coin / Chat: kept out of the underdog tally
}

// Participant is one row of GET /api/insights.
//
// UnderdogPicks counts underdog picks on locked matches. UnderdogDecided is
// the subset on completed matches, and UnderdogWins the subset of those that
// were correct, so the win rate is UnderdogWins / UnderdogDecided.
//
// RegionPicks[picked][opponent] counts picks of a team from region `picked`
// over a team from region `opponent`, on matches between two different known
// regions.
type Participant struct {
	ParticipantID   string                    `json:"participant_id"`
	DisplayName     string                    `json:"display_name"`
	UnderdogPicks   int                       `json:"underdog_picks"`
	UnderdogDecided int                       `json:"underdog_decided"`
	UnderdogWins    int                       `json:"underdog_wins"`
	RegionPicks     map[string]map[string]int `json:"region_picks"`
}

// Compute returns one entry per participant with at least one non-automatic
// pick on a locked match, sorted by display name. regions maps team name to
// region code; teams missing from it are skipped for region stats.
func Compute(matches []models.Match, picks []PickRow, regions map[string]string) []Participant {
	locked := make(map[string]models.Match, len(matches))
	for _, m := range matches {
		if m.Locked {
			locked[m.ID] = m
		}
	}

	humanCount := make(map[string]int)
	for _, p := range picks {
		if !p.Benchmark {
			humanCount[p.MatchID+"|"+p.Pick]++
		}
	}

	byID := make(map[string]*Participant)
	for _, p := range picks {
		m, ok := locked[p.MatchID]
		if !ok || p.AutoPicked {
			continue
		}
		row := byID[p.ParticipantID]
		if row == nil {
			row = &Participant{
				ParticipantID: p.ParticipantID,
				DisplayName:   p.DisplayName,
				RegionPicks:   map[string]map[string]int{},
			}
			byID[p.ParticipantID] = row
		}

		if scoring.IsUnderdogCount(humanCount[p.MatchID+"|"+p.Pick]) {
			row.UnderdogPicks++
			if m.Status == models.StatusCompleted && m.Winner != nil {
				row.UnderdogDecided++
				if *m.Winner == p.Pick {
					row.UnderdogWins++
				}
			}
		}

		picked, opponent := regions[m.TeamA], regions[m.TeamB]
		if p.Pick == models.PickB {
			picked, opponent = opponent, picked
		}
		if picked != "" && opponent != "" && picked != opponent {
			if row.RegionPicks[picked] == nil {
				row.RegionPicks[picked] = map[string]int{}
			}
			row.RegionPicks[picked][opponent]++
		}
	}

	out := make([]Participant, 0, len(byID))
	for _, row := range byID {
		out = append(out, *row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DisplayName < out[j].DisplayName })
	return out
}
