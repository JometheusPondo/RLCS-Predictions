interface SeedLabelProps {
  seed: number | null | undefined;
}

// SeedLabel renders a team's tournament seed as "#N" beside its name: one
// step smaller than the name and dimmed from the side's text colour, so it
// reads as grey on every pick state. Renders nothing for an unseeded side.
export function SeedLabel({ seed }: SeedLabelProps) {
  if (seed == null) {
    return null;
  }
  return <span className="shrink-0 text-xs font-normal opacity-60">#{seed}</span>;
}
