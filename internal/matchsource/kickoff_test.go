package matchsource

import (
	"os"
	"testing"

	"github.com/jometheuspondo/rlcs-predictions/internal/models"
)

func kickoffFixtures(t *testing.T) (bracket, schedule [][]string) {
	t.Helper()
	read := func(name string) [][]string {
		data, err := os.ReadFile("testdata/kickoff_" + name + ".csv")
		if err != nil {
			t.Fatal(err)
		}
		return readCSVString(t, string(data))
	}
	return read("bracket"), read("schedule")
}

func TestKickoffBracketScheduleAndFormats(t *testing.T) {
	bracket, schedule := kickoffFixtures(t)
	matches, err := parseKickoff(bracket, schedule, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 46 {
		t.Fatalf("got %d matches, want 46 (showmatch excluded)", len(matches))
	}

	days := make(map[string]int)
	byID := make(map[string]models.Match)
	for _, m := range matches {
		days[*m.EventDate]++
		byID[m.ID] = m
		if m.Status != models.StatusUpcoming || m.Round.Stage != models.StageBracket {
			t.Errorf("unexpected match: %+v", m)
		}
	}
	for date, count := range map[string]int{"2026-12-09": 16, "2026-12-10": 16, "2026-12-11": 4, "2026-12-12": 5, "2026-12-13": 5} {
		if days[date] != count {
			t.Errorf("%s: got %d matches, want %d", date, days[date], count)
		}
	}

	// FaZe Clan vs Team Vision opens Day 1 at 3:00 PM London (UTC in December).
	c := byID[sheetMatchID(3, models.StageBracket, "C")]
	if c.TeamA != "FaZe Clan" || c.TeamB != "Team Vision" || c.BestOf != 5 || *c.ScheduledAt != "2026-12-09T15:00:00Z" {
		t.Fatalf("match C: %+v", c)
	}

	// Unpublished times and unresolved teams stay as placeholders.
	q := byID[sheetMatchID(3, models.StageBracket, "Q")]
	if q.TeamA != "" || q.PlaceholderA == nil || *q.PlaceholderA != "Winner of I" || *q.ScheduledAt != "2026-12-10T00:00:00Z" {
		t.Fatalf("match Q: %+v", q)
	}

	// The schedule's slot wins over the bracket tab's stale one.
	w := byID[sheetMatchID(3, models.StageBracket, "W")]
	if w.Slot == nil || *w.Slot != "6A" || w.BestOf != 7 {
		t.Fatalf("match W: %+v", w)
	}

	// The champion bonus depends on the Grand Final's sort order.
	x := byID[sheetMatchID(3, models.StageBracket, "X")]
	if x.Round.Name != "Grand Final" || x.Round.SortOrder != models.SortOrderFinal || *x.EventDate != "2026-12-13" {
		t.Fatalf("grand final: %+v", x)
	}
}

func TestKickoffIdentityAndLockSurviveTeamResolution(t *testing.T) {
	bracket, schedule := kickoffFixtures(t)
	before, err := parseKickoff(bracket, schedule, 3)
	if err != nil {
		t.Fatal(err)
	}

	// Match A: Kansas City Pioneers win game 1; match I resolves its opponent.
	bracket[7][6] = "1"
	bracket[7][10] = "Kansas City Pioneers"
	after, err := parseKickoff(bracket, schedule, 3)
	if err != nil {
		t.Fatal(err)
	}

	find := func(matches []models.Match, label string) models.Match {
		id := sheetMatchID(3, models.StageBracket, label)
		for _, m := range matches {
			if m.ID == id {
				return m
			}
		}
		t.Fatalf("match %s missing", label)
		return models.Match{}
	}
	if find(before, "A").Status != models.StatusUpcoming || find(after, "A").Status != models.StatusLive {
		t.Fatal("match A did not go live after game 1")
	}
	if i := find(after, "I"); i.TeamB != "Kansas City Pioneers" || i.PlaceholderB != nil {
		t.Fatalf("match I did not resolve under the same ID: %+v", i)
	}
}

func TestKickoffSeedsFromTeamInformation(t *testing.T) {
	rows := readCSVString(t, `team_id,Seed,Team Name,Short Name
MENA1,1,Team Falcons,Falcons
SAM1,10,FURIA,FURIA
OCE2,23,Wildcard Gaming,WC
EU8,24,[EU Kick-Off Open Winner],
,,Crnovy,
`)
	seeds, err := parseKickoffSeeds(rows)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]models.TeamSeed{
		"Team Falcons": {Seed: 1, Region: "MENA"},
		"FURIA":        {Seed: 10, Region: "SAM"},
		"Wildcard":     {Seed: 23, Region: "OCE"},
	}
	if len(seeds) != len(want) {
		t.Fatalf("seeds = %v, want %v", seeds, want)
	}
	for team, seed := range want {
		if seeds[team] != seed {
			t.Fatalf("seeds = %v, want %v", seeds, want)
		}
	}

	noIDs, err := parseKickoffSeeds(readCSVString(t, "Seed,Team Name\n1,A\n"))
	if err != nil || noIDs["A"] != (models.TeamSeed{Seed: 1}) {
		t.Fatalf("seeds without team ids = %v, %v", noIDs, err)
	}

	dup := readCSVString(t, "Seed,Team Name\n1,A\n1,B\n")
	if _, err := parseKickoffSeeds(dup); err == nil {
		t.Fatal("duplicate seed accepted")
	}
	if _, err := parseKickoffSeeds(readCSVString(t, "Rank,Team\n1,A\n")); err == nil {
		t.Fatal("missing headers accepted")
	}
}
