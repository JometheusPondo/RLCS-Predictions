package insights

import (
	"testing"

	"github.com/jometheuspondo/rlcs-predictions/internal/models"
)

func TestComputeUnderdogsAndRegions(t *testing.T) {
	a, b := models.PickA, models.PickB
	matches := []models.Match{
		{ID: "done", TeamA: "Falcons", TeamB: "NRG", Locked: true, Status: models.StatusCompleted, Winner: &b},
		{ID: "live", TeamA: "Vitality", TeamB: "FURIA", Locked: true, Status: models.StatusLive},
		{ID: "same", TeamA: "Vitality", TeamB: "Karmine", Locked: true, Status: models.StatusLive},
		{ID: "open", TeamA: "Falcons", TeamB: "NRG", Status: models.StatusUpcoming},
	}
	regions := map[string]string{"Falcons": "MENA", "NRG": "NA", "Vitality": "EU", "FURIA": "SAM", "Karmine": "EU"}

	// "done": 5 humans on A, alice alone on B (underdog, correct). Alice is
	// also alone on "live" and "same", so those are underdog picks too. The Coin
	// also on B does not push B past the cutoff.
	picks := []PickRow{
		{ParticipantID: "alice", DisplayName: "Alice", MatchID: "done", Pick: b},
		{ParticipantID: "the-coin", DisplayName: "The Coin", MatchID: "done", Pick: b, Benchmark: true},
		{ParticipantID: "alice", DisplayName: "Alice", MatchID: "live", Pick: a},
		{ParticipantID: "alice", DisplayName: "Alice", MatchID: "same", Pick: a},
		{ParticipantID: "alice", DisplayName: "Alice", MatchID: "open", Pick: b},
		{ParticipantID: "auto", DisplayName: "Auto", MatchID: "live", Pick: b, AutoPicked: true},
	}
	for _, id := range []string{"b1", "b2", "b3", "b4", "b5"} {
		picks = append(picks, PickRow{ParticipantID: id, DisplayName: id, MatchID: "done", Pick: a})
	}

	rows := Compute(matches, picks, regions)
	byID := map[string]Participant{}
	for _, r := range rows {
		byID[r.ParticipantID] = r
	}

	if _, ok := byID["auto"]; ok {
		t.Fatal("participant with only automatic picks listed")
	}

	alice := byID["alice"]
	if alice.UnderdogPicks != 3 || alice.UnderdogDecided != 1 || alice.UnderdogWins != 1 {
		t.Fatalf("alice underdogs = %+v", alice)
	}
	if alice.RegionPicks["NA"]["MENA"] != 1 || alice.RegionPicks["EU"]["SAM"] != 1 || len(alice.RegionPicks) != 2 {
		t.Fatalf("alice regions = %v", alice.RegionPicks)
	}

	coin := byID["the-coin"]
	if coin.UnderdogPicks != 1 || coin.UnderdogWins != 1 {
		t.Fatalf("benchmark underdogs = %+v", coin)
	}

	b1 := byID["b1"]
	if b1.UnderdogPicks != 0 || b1.RegionPicks["MENA"]["NA"] != 1 {
		t.Fatalf("majority picker = %+v", b1)
	}
}
