package matchsource

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/jometheuspondo/rlcs-predictions/internal/models"
)

// Club Championship Kick-Off LAN, Copper Box Arena, London, December 9–13, 2026.
const (
	KickoffSpreadsheetID = "1cKM6CwPLHrN1ncAcy8O4A5SSJSK5eUp2dyEIq_TfHoU"
	KickoffTimezone      = "Europe/London"

	kickoffBracketGID  = "646707458"
	kickoffScheduleGID = "1663218581"
	kickoffTeamInfoGID = "737110001"
)

// kickoffFirstDay is the venue calendar date of "Day 1".
var kickoffFirstDay = time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC)

// kickoffRounds maps each Bracket Output heading to its display order and its
// expected number of matches. The Grand Final keeps SortOrderFinal so the
// champion bonus finds it. Best-of lengths come from the sheet itself.
var kickoffRounds = map[string]struct {
	order, count int
}{
	"Upper Round 1":       {100, 8},
	"Upper Round 2":       {200, 8},
	"Lower Round 1":       {300, 8},
	"Upper Quarterfinals": {400, 4},
	"Lower Round 2":       {500, 4},
	"Lower Round 3":       {600, 4},
	"Upper Semifinals":    {700, 2},
	"Lower Round 4":       {800, 2},
	"Upper Final":         {900, 1},
	"Lower Quarterfinals": {1000, 2},
	"Lower Semifinal":     {1100, 1},
	"Lower Final":         {1150, 1},
	"Grand Final":         {models.SortOrderFinal, 1},
}

// KickoffSource imports the 24-team double-elimination bracket. The
// showmatch tab is an exhibition and is deliberately not imported.
type KickoffSource struct {
	sheet *SheetSource
}

func NewKickoffSource(tournamentID int, spreadsheetID string, logger *slog.Logger) (*KickoffSource, error) {
	if spreadsheetID == "" {
		return nil, fmt.Errorf("Kick-Off spreadsheet ID required")
	}
	if logger == nil {
		logger = slog.Default()
	}

	// The Kick-Off has no group tab, so the shared fetcher is built directly
	// rather than through NewSheetSource's group-stage validation.
	sheet := &SheetSource{
		httpClient:    &http.Client{Timeout: 30 * time.Second},
		spreadsheetID: spreadsheetID,
		bracketGID:    kickoffBracketGID,
		scheduleGID:   kickoffScheduleGID,
		tournamentID:  tournamentID,
		logger:        logger,
	}
	return &KickoffSource{sheet: sheet}, nil
}

// FetchMatches returns a complete, validated bracket or an error; partial
// updates are never returned.
func (s *KickoffSource) FetchMatches(ctx context.Context) ([]models.Match, error) {
	bracket, err := s.sheet.fetchCSV(ctx, s.sheet.bracketGID)
	if err != nil {
		return nil, fmt.Errorf("Kick-Off bracket tab: %w", err)
	}
	schedule, err := s.sheet.fetchCSV(ctx, s.sheet.scheduleGID)
	if err != nil {
		return nil, fmt.Errorf("Kick-Off schedule tab: %w", err)
	}
	return parseKickoff(bracket, schedule, s.sheet.tournamentID)
}

// FetchSeeds reads each team's seed and region from the Team Information tab.
func (s *KickoffSource) FetchSeeds(ctx context.Context) (map[string]models.TeamSeed, error) {
	rows, err := s.sheet.fetchCSV(ctx, kickoffTeamInfoGID)
	if err != nil {
		return nil, fmt.Errorf("Kick-Off team information tab: %w", err)
	}
	return parseKickoffSeeds(rows)
}

// parseKickoffSeeds finds the "Seed" and "Team Name" columns by header and
// keeps every row with a whole-number seed and a real team name. Rows still
// holding a bracketed placeholder ("[EU Kick-Off Open Winner]") are skipped.
// The region comes from the optional "team_id" column ("MENA1" → "MENA");
// without that column every region is "".
func parseKickoffSeeds(rows [][]string) (map[string]models.TeamSeed, error) {
	if len(rows) == 0 {
		return nil, fmt.Errorf("Kick-Off team information is empty")
	}
	seedCol, nameCol, idCol := -1, -1, -1
	for col, cell := range rows[0] {
		switch strings.TrimSpace(cell) {
		case "Seed":
			seedCol = col
		case "Team Name":
			nameCol = col
		case "team_id":
			idCol = col
		}
	}
	if seedCol < 0 || nameCol < 0 {
		return nil, fmt.Errorf("Kick-Off team information headers changed")
	}

	seeds := make(map[string]models.TeamSeed)
	taken := make(map[int]string)
	for _, row := range rows[1:] {
		seed, err := strconv.Atoi(strings.TrimSpace(cellInRow(row, seedCol)))
		name := strings.TrimSpace(cellInRow(row, nameCol))
		if err != nil || seed < 1 || name == "" || strings.HasPrefix(name, "[") || looksLikePlaceholderTeamName(name) {
			continue
		}
		name = normalizeTeamName(name)
		if other, dup := taken[seed]; dup {
			return nil, fmt.Errorf("Kick-Off seed %d given to both %s and %s", seed, other, name)
		}
		taken[seed] = name
		seeds[name] = models.TeamSeed{Seed: seed, Region: regionFromTeamID(cellInRow(row, idCol))}
	}
	return seeds, nil
}

// regionFromTeamID returns the leading letters of a sheet team id, uppercased
// ("MENA1" → "MENA", "eu8" → "EU"). A blank or missing id gives "".
func regionFromTeamID(id string) string {
	id = strings.ToUpper(strings.TrimSpace(id))
	end := 0
	for end < len(id) && id[end] >= 'A' && id[end] <= 'Z' {
		end++
	}
	return id[:end]
}

func parseKickoff(bracket, schedule [][]string, tournamentID int) ([]models.Match, error) {
	matches := make([]models.Match, 0, 46)
	counts := make(map[string]int)
	seen := make(map[string]bool)

	for row := range bracket {
		for col := range bracket[row] {
			label := strings.TrimSpace(cellAt(bracket, row, col))
			if !isKickoffLabel(label) || !strings.HasPrefix(strings.TrimSpace(cellAt(bracket, row, col+4)), "Day ") {
				continue
			}

			round, bestOf, err := kickoffRoundAbove(bracket, row, col)
			if err != nil {
				return nil, fmt.Errorf("Kick-Off match %s: %w", label, err)
			}
			spec, ok := kickoffRounds[round]
			if !ok {
				return nil, fmt.Errorf("Kick-Off match %s: unknown round %q", label, round)
			}

			m, err := cellMatch(bracket, row, col, tournamentID, models.StageBracket, round, spec.order, bestOf, kickoffDate)
			if err != nil {
				return nil, err
			}
			if seen[label] {
				return nil, fmt.Errorf("Kick-Off duplicate match %s", label)
			}
			seen[label] = true
			counts[round]++
			matches = append(matches, m)
		}
	}

	for round, spec := range kickoffRounds {
		if counts[round] != spec.count {
			return nil, fmt.Errorf("Kick-Off %s: found %d matches, expected %d", round, counts[round], spec.count)
		}
	}
	if err := overlayKickoffSchedule(matches, schedule, tournamentID); err != nil {
		return nil, err
	}
	return matches, nil
}

// isKickoffLabel accepts the bracket's one- or two-letter match letters.
func isKickoffLabel(label string) bool {
	if len(label) < 1 || len(label) > 2 {
		return false
	}
	for _, r := range label {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}

// kickoffRoundAbove finds the nearest "Best of N" heading above a match letter
// in the same column; the round name sits directly above that heading.
func kickoffRoundAbove(rows [][]string, row, col int) (string, int, error) {
	for r := row - 1; r > 0; r-- {
		cell := strings.TrimSpace(cellAt(rows, r, col))
		if !strings.HasPrefix(cell, "Best of ") {
			continue
		}
		bestOf, err := strconv.Atoi(strings.TrimPrefix(cell, "Best of "))
		if err != nil || bestOf%2 == 0 || bestOf < 1 || bestOf > 7 {
			return "", 0, fmt.Errorf("invalid series length %q", cell)
		}
		return strings.TrimSpace(cellAt(rows, r-1, col)), bestOf, nil
	}
	return "", 0, fmt.Errorf("no round heading above")
}

// kickoffDate converts "Day N ..." to the venue calendar date.
func kickoffDate(slot string) (string, error) {
	fields := strings.Fields(slot)
	if len(fields) < 2 || fields[0] != "Day" {
		return "", fmt.Errorf("invalid Kick-Off day %q", slot)
	}
	n, err := strconv.Atoi(fields[1])
	if err != nil || n < 1 || n > 5 {
		return "", fmt.Errorf("invalid Kick-Off day %q", slot)
	}
	return kickoffFirstDay.AddDate(0, 0, n-1).Format("2006-01-02"), nil
}

// overlayKickoffSchedule applies the Overall Schedule's venue date, stream
// slot and published start time. A blank start stays "Time to be confirmed";
// rows for matches outside the bracket (the showmatch) are ignored.
func overlayKickoffSchedule(matches []models.Match, rows [][]string, tournamentID int) error {
	if len(rows) == 0 {
		return fmt.Errorf("Kick-Off schedule is empty")
	}
	header := rows[0]
	if strings.TrimSpace(cellInRow(header, 1)) != "Day/Stream" ||
		strings.TrimSpace(cellInRow(header, 2)) != "Stage" ||
		strings.TrimSpace(cellInRow(header, 9)) != "Scheduled Start" ||
		strings.TrimSpace(cellInRow(header, 14)) != "Date" {
		return fmt.Errorf("Kick-Off schedule headers changed")
	}
	zone, err := time.LoadLocation(KickoffTimezone)
	if err != nil {
		return err
	}

	byID := make(map[string]*models.Match, len(matches))
	for i := range matches {
		byID[matches[i].ID] = &matches[i]
	}

	for _, row := range rows[1:] {
		label := strings.TrimSpace(cellInRow(row, 0))
		m := byID[sheetMatchID(tournamentID, models.StageBracket, label)]
		if m == nil {
			continue
		}

		date := strings.TrimSpace(cellInRow(row, 14))
		if _, err := time.Parse("2006-01-02", date); err != nil {
			return fmt.Errorf("Kick-Off schedule date %q for %s: %w", date, label, err)
		}
		m.EventDate = &date
		midnight := date + "T00:00:00Z"
		m.ScheduledAt = &midnight
		if pos := slotPosFromSlot(cellInRow(row, 1)); pos != nil {
			m.Slot = pos
		}

		raw := strings.ToUpper(strings.TrimSpace(cellInRow(row, 9)))
		if raw == "" {
			continue
		}
		var start time.Time
		for _, layout := range []string{"2006-01-02 3:04 PM", "2006-01-02 3:04:05 PM"} {
			start, err = time.ParseInLocation(layout, date+" "+raw, zone)
			if err == nil {
				break
			}
		}
		if err != nil {
			return fmt.Errorf("invalid Kick-Off start %q for %s: %w", raw, label, err)
		}
		stamp := start.UTC().Format(time.RFC3339)
		m.ScheduledAt = &stamp
	}
	return nil
}
