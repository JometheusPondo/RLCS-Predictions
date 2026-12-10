import { useMemo, useState, type ReactNode } from 'react';
import { useQuery } from '@tanstack/react-query';

import { api } from '../api/client';
import { useEvent } from '../lib/events';
import { SkeletonRow } from '../components/Skeleton';
import type { InsightParticipant } from '../types/api';

type Region = 'EU' | 'NA' | 'SAM' | 'MENA';

const REGION_COLORS: Record<Region, string> = {
  EU: '#0ea5e9',
  NA: '#f97316',
  SAM: '#facc15',
  MENA: '#22c55e',
};

const REGION_PAIRS: [Region, Region][] = [
  ['EU', 'NA'],
  ['MENA', 'SAM'],
  ['EU', 'MENA'],
  ['EU', 'SAM'],
  ['NA', 'MENA'],
  ['NA', 'SAM'],
];

const STAT_BAR_COLOR = '#8b5cf6';

// Prediction Insights: how each participant picks in the selected event. The
// server builds every number from locked matches only and leaves out the
// automatic higher-seed picks.
export function InsightsPage() {
  const { event } = useEvent();

  const insightsQuery = useQuery({
    queryKey: ['insights', event.id],
    queryFn: () => api.getInsights(event.id),
    refetchInterval: event.is_active ? 30_000 : false,
  });

  const rows = insightsQuery.data ?? [];

  return (
    <main className="mx-auto max-w-2xl px-4 py-6">
      <h1 className="text-2xl font-semibold tracking-tight">Prediction Insights</h1>

      {insightsQuery.isPending && (
        <ol className="mt-6 space-y-1">
          <SkeletonRow />
          <SkeletonRow />
          <SkeletonRow />
        </ol>
      )}

      {insightsQuery.error && (
        <p className="mt-6 text-sm text-red-400">
          Couldn&rsquo;t load insights: {insightsQuery.error.message}
        </p>
      )}

      {insightsQuery.data && rows.length === 0 && (
        <p className="mt-6 text-sm text-zinc-500">No locked matches yet.</p>
      )}

      {rows.length > 0 && (
        <>
          <UnderdogTotalSection rows={rows} />
          <UnderdogWinSection rows={rows} />
          <RegionBiasSection rows={rows} />
        </>
      )}
    </main>
  );
}

// UnderdogTotalSection ranks participants by underdog picks on locked
// matches. Bars are scaled to the highest total.
function UnderdogTotalSection({ rows }: { rows: InsightParticipant[] }) {
  const sorted = useMemo(
    () => [...rows].sort((a, b) => b.underdog_picks - a.underdog_picks || a.display_name.localeCompare(b.display_name)),
    [rows],
  );

  const max = Math.max(1, ...sorted.map((r) => r.underdog_picks));

  return (
    <Section title="Underdog Pick Total">
      {sorted.map((r) => (
        <StatRow
          key={r.participant_id}
          name={r.display_name}
          fraction={r.underdog_picks / max}
          value={String(r.underdog_picks)}
        />
      ))}
    </Section>
  );
}

// UnderdogWinSection ranks participants by the share of their decided
// underdog picks that won. Anyone with no decided underdog pick shows "-"
// and sorts last.
function UnderdogWinSection({ rows }: { rows: InsightParticipant[] }) {
  const sorted = useMemo(
    () => [...rows].sort((a, b) =>
      winRate(b) - winRate(a)
      || b.underdog_wins - a.underdog_wins
      || a.display_name.localeCompare(b.display_name)),
    [rows],
  );

  return (
    <Section title="Underdog Win %">
      {sorted.map((r) => {
        const decided = r.underdog_decided > 0;
        const rate = decided ? r.underdog_wins / r.underdog_decided : 0;
        return (
          <StatRow
            key={r.participant_id}
            name={r.display_name}
            fraction={rate}
            value={decided ? `${Math.round(rate * 100)}%` : '-'}
          />
        );
      })}
    </Section>
  );
}

// winRate is the sort key for the win % section; -1 puts rows with no decided
// underdog picks below a real 0%.
function winRate(r: InsightParticipant): number {
  return r.underdog_decided > 0 ? r.underdog_wins / r.underdog_decided : -1;
}

// RegionBiasSection shows, for the region pairing picked in the dropdown,
// what share of each participant's picks on those matches went to each side.
// Participants with no picks on that pairing are left out.
function RegionBiasSection({ rows }: { rows: InsightParticipant[] }) {
  const [pairIndex, setPairIndex] = useState(0);
  const [left, right] = REGION_PAIRS[pairIndex];

  const entries = useMemo(() => {
    const list = rows
      .map((r) => {
        const leftPicks = r.region_picks[left]?.[right] ?? 0;
        const rightPicks = r.region_picks[right]?.[left] ?? 0;
        return { row: r, leftPicks, total: leftPicks + rightPicks };
      })
      .filter((e) => e.total > 0);

    list.sort((a, b) =>
      b.leftPicks / b.total - a.leftPicks / a.total
      || b.total - a.total
      || a.row.display_name.localeCompare(b.row.display_name));
    return list;
  }, [rows, left, right]);

  return (
    <Section title="Region Bias" subtitle="Region picked when picking an international match">
      <select
        aria-label="Region pairing"
        value={pairIndex}
        onChange={(e) => setPairIndex(Number(e.target.value))}
        className="mb-3 rounded-md border border-zinc-700 bg-zinc-900 px-3 py-2 text-sm text-zinc-100"
      >
        {REGION_PAIRS.map(([a, b], i) => (
          <option key={`${a}-${b}`} value={i}>{a} vs. {b}</option>
        ))}
      </select>

      {entries.length === 0 && (
        <p className="text-sm text-zinc-500">No picks on locked {left} vs. {right} matches.</p>
      )}

      {entries.map((e) => (
        <RegionRow
          key={e.row.participant_id}
          name={e.row.display_name}
          left={left}
          right={right}
          leftPicks={e.leftPicks}
          total={e.total}
        />
      ))}
    </Section>
  );
}

interface SectionProps {
  title: string;
  subtitle?: string;
  children: ReactNode;
}

function Section({ title, subtitle, children }: SectionProps) {
  return (
    <section className="mt-8">
      <h2 className="text-lg font-semibold tracking-tight">{title}</h2>
      {subtitle && <p className="mt-0.5 text-sm text-zinc-400">{subtitle}</p>}
      <div className="mt-3 space-y-2">{children}</div>
    </section>
  );
}

interface StatRowProps {
  name: string;
  fraction: number;
  value: string;
}

// StatRow is one participant line: name, a bar filled to `fraction` (0-1),
// and the number it represents.
function StatRow({ name, fraction, value }: StatRowProps) {
  return (
    <div className="grid grid-cols-[7rem_1fr_3rem] items-center gap-3 text-sm">
      <span className="truncate text-zinc-100">{name}</span>

      <div className="h-4 overflow-hidden rounded-sm bg-zinc-800">
        <div className="h-full" style={{ width: `${fraction * 100}%`, backgroundColor: STAT_BAR_COLOR }} />
      </div>

      <span className="whitespace-nowrap font-semibold text-zinc-100">{value}</span>
    </div>
  );
}

interface RegionRowProps {
  name: string;
  left: Region;
  right: Region;
  leftPicks: number;
  total: number;
}

// RegionRow is one participant's split between two regions: one unoutlined
// bar with each side's percentage centered in its own segment, and the
// region names at either end.
function RegionRow({ name, left, right, leftPicks, total }: RegionRowProps) {
  const leftPct = Math.round((leftPicks / total) * 100);
  const rightPct = 100 - leftPct;

  return (
    <div className="grid grid-cols-[7rem_3rem_1fr_3rem] items-center gap-2 text-sm">
      <span className="truncate text-zinc-100">{name}</span>

      <span className="text-right font-semibold text-zinc-100">{left}</span>
      <div className="flex h-7 overflow-hidden rounded-sm">
        <Segment pct={leftPct} color={REGION_COLORS[left]} />
        <Segment pct={rightPct} color={REGION_COLORS[right]} />
      </div>
      <span className="font-semibold text-zinc-100">{right}</span>
    </div>
  );
}

// Segment is one region's share of a RegionRow bar, sized by flex-grow so a
// 0% side can still show a small unlabeled block of its color. Its label is
// hidden when the segment is too narrow to hold it.
function Segment({ pct, color }: { pct: number; color: string }) {
  if (pct === 0) {
    return <div className="h-full w-2 flex-none" style={{ backgroundColor: color }} />;
  }

  return (
    <div
      className="flex h-full min-w-0 basis-0 items-center justify-center text-xs font-bold text-zinc-950"
      style={{ flexGrow: pct, backgroundColor: color }}
    >
      {pct >= 10 && `${pct}%`}
    </div>
  );
}
