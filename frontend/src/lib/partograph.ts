// Pure data preparation for the partograph (WHO Labour Care Guide chart).
// Abnormal marks come from the server's alerts, never from thresholds
// re-implemented here: the clinical rules have one source of truth.

import { isBP } from './format';
import type { Alert, Encounter, Observation } from './types';

export interface Point {
  id: string;
  t: number;
  value: number;
  observedAt: string;
  abnormal: boolean;
}

export interface BPPoint {
  id: string;
  t: number;
  systolic: number;
  diastolic: number;
  observedAt: string;
  abnormal: boolean;
}

export interface TextPoint {
  id: string;
  t: number;
  value: string;
  observedAt: string;
  abnormal: boolean;
}

export interface StageMark {
  t: number;
  label: string;
}

export interface PartographData {
  start: number;
  end: number;
  now: number;
  fhr: Point[];
  cervix: Point[];
  contractions: Point[];
  pulse: Point[];
  bp: BPPoint[];
  temperature: Point[];
  liquor: TextPoint[];
  stages: StageMark[];
}

const HOUR = 3_600_000;
/** India has one time zone and no daylight saving: IST is UTC+05:30. */
export const IST_OFFSET = 330 * 60_000;

/** Latest active revision of each observation, in chart time order. */
export function currentObservations(rows: Observation[]): Observation[] {
  const byRoot = new Map<string, Observation>();
  for (const o of rows) {
    const prior = byRoot.get(o.rootId);
    if (!prior || o.revision > prior.revision) byRoot.set(o.rootId, o);
  }
  return [...byRoot.values()]
    .filter((o) => o.status === 'active')
    .sort((a, b) => Date.parse(a.observedAt) - Date.parse(b.observedAt));
}

const STAGE_TEXT: Record<string, string> = { second: 'Second stage', birth: 'Birth', transferred: 'Transfer', closed: 'Closed' };

export function buildPartograph(encounter: Encounter, rows: Observation[], alerts: Alert[], asOf: string): PartographData {
  const flagged = new Set(alerts.filter((a) => a.status !== 'invalidated').map((a) => a.source.observationId));
  const now = Date.parse(asOf);
  const obs = currentObservations(rows).filter((o) => Date.parse(o.observedAt) <= now);
  const data: PartographData = {
    start: 0, end: 0, now, fhr: [], cervix: [], contractions: [], pulse: [], bp: [], temperature: [], liquor: [], stages: [],
  };
  const numeric: Partial<Record<string, Point[]>> = {
    fhr: data.fhr, dilation: data.cervix, contractions: data.contractions, pulse: data.pulse, temperature: data.temperature,
  };
  for (const o of obs) {
    const base = { id: o.id, t: Date.parse(o.observedAt), observedAt: o.observedAt, abnormal: flagged.has(o.id) };
    const list = numeric[o.field];
    if (list && typeof o.value === 'number') list.push({ ...base, value: o.value });
    else if (o.field === 'bp' && isBP(o.value)) data.bp.push({ ...base, systolic: o.value.systolic, diastolic: o.value.diastolic });
    else if (o.field === 'liquor' && typeof o.value === 'string') data.liquor.push({ ...base, value: o.value });
  }
  for (const ev of encounter.stageHistory.slice(1)) {
    const label = ev.pushing ? 'Pushing' : STAGE_TEXT[ev.stage];
    if (label) data.stages.push({ t: Date.parse(ev.effectiveAt), label });
  }
  // The chart starts at the active first stage (or the first reading, if
  // earlier) and always shows at least six hours, ending just past now.
  const firstStage = encounter.stageHistory.find((e) => e.stage === 'first')?.effectiveAt ?? encounter.admittedAt;
  const times = obs.map((o) => Date.parse(o.observedAt));
  const start = Math.min(Date.parse(firstStage), ...(times.length ? times : [now]));
  // Align the window to whole hours on the ward clock (IST), not UTC.
  data.start = Math.floor((start + IST_OFFSET) / HOUR) * HOUR - IST_OFFSET;
  // Labour over (born, transferred, closed): the chart ends two hours after
  // the last reading or event, not at "now", which may be days later after
  // the follow-up check-ins. Otherwise a few readings drown in a week of
  // empty hours.
  let until = now;
  if (encounter.stage !== 'first' && encounter.stage !== 'second') {
    const last = Math.max(...times, ...data.stages.map((s) => s.t), Date.parse(firstStage));
    until = Math.min(now, last + 2 * HOUR);
  }
  data.end = Math.max(Math.ceil((until + HOUR / 2 + IST_OFFSET) / HOUR) * HOUR - IST_OFFSET, data.start + 6 * HOUR);
  return data;
}

/** Hours between time labels so that at most `max` labels fit. */
export function tickStep(start: number, end: number, max: number): number {
  const hours = (end - start) / HOUR;
  return [1, 2, 3, 4, 6, 12, 24, 48].find((h) => hours / h <= Math.max(1, max)) ?? 48;
}

/** Map a domain onto a pixel range. */
export function scale(domain: [number, number], range: [number, number]): (v: number) => number {
  const [d0, d1] = domain;
  const [r0, r1] = range;
  const k = d1 === d0 ? 0 : (r1 - r0) / (d1 - d0);
  return (v) => r0 + (v - d0) * k;
}

/** Whole-hour ticks on the ward clock across the chart window. */
export function hourTicks(start: number, end: number, offset = IST_OFFSET, stepHours = 1): number[] {
  const out: number[] = [];
  const step = stepHours * HOUR;
  for (let t = Math.ceil((start + offset) / step) * step - offset; t <= end; t += step) out.push(t);
  return out;
}

/** Rows for labels along the axis so that none overlaps the one before. */
export function labelRows(xs: number[], minGap: number): number[] {
  const lastInRow: number[] = [];
  return xs.map((x) => {
    let row = lastInRow.findIndex((r) => x - r >= minGap);
    if (row < 0) row = lastInRow.length;
    lastInRow[row] = x;
    return row;
  });
}

/** Nearest point to a time, for the hover crosshair. */
export function nearest<T extends { t: number }>(points: T[], t: number): T | undefined {
  let best: T | undefined;
  for (const p of points) if (!best || Math.abs(p.t - t) < Math.abs(best.t - t)) best = p;
  return best;
}
