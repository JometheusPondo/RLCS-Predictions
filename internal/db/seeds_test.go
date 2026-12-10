package db

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/jometheuspondo/rlcs-predictions/internal/models"
)

func TestAutoPickHigherSeedAtLock(t *testing.T) {
	ctx := context.Background()
	database, err := Open(filepath.Join(t.TempDir(), "seeds.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if err = database.Migrate(ctx, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}

	old, err := database.ActivateTournament(ctx, "old", "Old Event", "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if err = database.ReplaceTeamSeeds(ctx, old.ID, map[string]models.TeamSeed{"FURIA": {Seed: 10}, "AGG": {Seed: 7}}); err != nil {
		t.Fatal(err)
	}
	event, err := database.ActivateTournament(ctx, "kickoff", "Kick-Off", "Europe/London")
	if err != nil {
		t.Fatal(err)
	}
	if err = database.ReplaceTeamSeeds(ctx, old.ID, map[string]models.TeamSeed{"FURIA": {Seed: 1}}); !errors.Is(err, ErrEventReadOnly) {
		t.Fatalf("archived seeds writable: %v", err)
	}
	if err = database.ReplaceTeamSeeds(ctx, event.ID, map[string]models.TeamSeed{
		"FURIA": {Seed: 10, Region: "SAM"},
		"AGG":   {Seed: 7, Region: "NA"},
		"NRG":   {Seed: 15, Region: "NA"},
		"PWR":   {Seed: 14, Region: "OCE"},
	}); err != nil {
		t.Fatal(err)
	}

	for _, q := range []string{
		`INSERT INTO participants (id, display_name) VALUES ('alice','Alice'), ('bob','Bob'), ('the-coin','The Coin'), ('chat','Chat'), ('lief','Lief'), ('lief-2','LIEF ')`,
		`INSERT INTO rounds (id, tournament_id, stage, sort_order, name) VALUES (10, ` + strconv.Itoa(old.ID) + `, 'bracket', 100, 'R1'), (20, ` + strconv.Itoa(event.ID) + `, 'bracket', 100, 'R1')`,
		`INSERT INTO matches (id, round_id, team_a, team_b, status) VALUES
			('old-live', 10, 'FURIA', 'AGG', 'live'),
			('live', 20, 'FURIA', 'AGG', 'live'),
			('done', 20, 'PWR', 'NRG', 'completed'),
			('upcoming', 20, 'NRG', 'AGG', 'upcoming'),
			('unseeded', 20, 'FURIA', 'Mystery', 'live')`,
		`INSERT INTO matches (id, round_id, team_a, team_b, status, placeholder_b) VALUES ('tbd', 20, 'FURIA', '', 'live', 'Winner of A')`,
		`INSERT INTO predictions (participant_id, match_id, pick) VALUES ('alice', 'live', 'A')`,
	} {
		if _, err = database.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}

	store := database.ForTournament(event.ID)
	matches, err := store.ListMatches(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range matches {
		if m.ID == "live" && (m.SeedA == nil || *m.SeedA != 10 || m.SeedB == nil || *m.SeedB != 7) {
			t.Fatalf("seeds not joined: %+v", m)
		}
		if m.ID == "tbd" && m.SeedB != nil {
			t.Fatalf("placeholder side got a seed: %+v", m)
		}
	}

	added, err := store.AutoPickHigherSeed(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if added != 3 {
		t.Fatalf("added %d picks, want 3 (bob on live, alice and bob on done)", added)
	}
	again, err := store.AutoPickHigherSeed(ctx)
	if err != nil || again != 0 {
		t.Fatalf("second run added %d (%v), want 0", again, err)
	}
	if _, err = database.ForTournament(old.ID).AutoPickHigherSeed(ctx); !errors.Is(err, ErrEventReadOnly) {
		t.Fatalf("archived event auto-picked: %v", err)
	}

	rows, err := database.QueryContext(ctx, `SELECT participant_id, match_id, pick, auto_picked FROM predictions ORDER BY match_id, participant_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := []string{}
	for rows.Next() {
		var who, match, pick string
		var auto int
		if err := rows.Scan(&who, &match, &pick, &auto); err != nil {
			t.Fatal(err)
		}
		got = append(got, who+"/"+match+"/"+pick+"/"+strconv.Itoa(auto))
	}
	want := []string{"alice/done/A/1", "bob/done/A/1", "alice/live/A/0", "bob/live/B/1"}
	if len(got) != len(want) {
		t.Fatalf("predictions = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("predictions = %v, want %v", got, want)
		}
	}

	insightRows, err := store.Insights(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(insightRows) != 1 || insightRows[0].ParticipantID != "alice" || insightRows[0].RegionPicks["SAM"]["NA"] != 1 {
		t.Fatalf("insights = %+v, want only alice's own pick of FURIA (SAM) over AGG (NA)", insightRows)
	}
}
