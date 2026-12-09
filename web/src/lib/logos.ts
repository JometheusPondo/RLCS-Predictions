// logoSrc maps a team name to its logo URL under the served /logos/ directory.
//
// Logo files are named with the team's exact name as it appears in match data
// (e.g. "Team Vitality.png", "FUT Esports.png"), so the only transform is
// URL-encoding to make spaces and punctuation safe in the path. To add a new
// team's logo, drop "<exact team name>.png" into web/public/logos/ — no code
// change, no slug rules to remember.
//
// LOGO_VERSION is part of the URL so a deploy that adds or replaces logos
// never reuses a stale Cloudflare cache entry for the same path. Bump it
// whenever files in web/public/logos/ change.
const LOGO_VERSION = 'club-kickoff-2027-2';

export function logoSrc(teamName: string): string {
  return `/logos/${encodeURIComponent(teamName)}.png?v=${LOGO_VERSION}`;
}
