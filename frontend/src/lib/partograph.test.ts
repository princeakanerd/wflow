import { buildPartograph, currentObservations, hourTicks, labelRows, nearest, scale, tickStep } from './partograph';
import type { Alert, Encounter, Observation } from './types';

const encounter: Encounter = {
  id: 'e1', name: 'Meena', age: 28, parity: 2, stage: 'second', stageStartedAt: '2026-11-27T06:00:00.000Z',
  admittedAt: '2026-11-27T04:00:00.000Z', revision: 3, registrationId: null, riskNotes: null,
  stageHistory: [
    { stage: 'first', effectiveAt: '2026-11-27T04:00:00.000Z', recordedAt: '', actorId: 'x', pushing: false, reason: null, destination: null, birth: null },
    { stage: 'second', effectiveAt: '2026-11-27T06:00:00.000Z', recordedAt: '', actorId: 'x', pushing: false, reason: null, destination: null, birth: null },
    { stage: 'second', effectiveAt: '2026-11-27T06:20:00.000Z', recordedAt: '', actorId: 'x', pushing: true, reason: null, destination: null, birth: null },
  ],
};

function obs(id: string, field: string, value: Observation['value'], at: string, extra: Partial<Observation> = {}): Observation {
  return { id, rootId: id, revision: 1, encounterId: 'e1', bed: 3, field, value, unit: null, observedAt: at, recordedAt: at,
    status: 'active', source: { kind: 'typed' }, requiresRepeat: false, ...extra };
}

describe('currentObservations', () => {
  it('keeps the latest revision per root and drops voided ones', () => {
    const rows = [
      obs('a', 'fhr', 144, '2026-11-27T05:00:00.000Z'),
      obs('a2', 'fhr', 148, '2026-11-27T05:00:00.000Z', { rootId: 'a', revision: 2 }),
      obs('b', 'pulse', 90, '2026-11-27T04:30:00.000Z', { status: 'voided' }),
      obs('c', 'fhr', 140, '2026-11-27T04:45:00.000Z'),
    ];
    expect(currentObservations(rows).map((o) => o.id)).toEqual(['c', 'a2']);
  });
});

describe('buildPartograph', () => {
  const rows = [
    obs('f1', 'fhr', 140, '2026-11-27T04:30:00.000Z'),
    obs('f2', 'fhr', 104, '2026-11-27T05:00:00.000Z'),
    obs('d1', 'dilation', 6, '2026-11-27T04:00:00.000Z'),
    obs('p1', 'bp', { systolic: 150, diastolic: 95 }, '2026-11-27T05:00:00.000Z'),
    obs('l1', 'liquor', 'clear', '2026-11-27T05:00:00.000Z'),
    obs('future', 'fhr', 150, '2026-11-27T09:00:00.000Z'),
  ];
  const alerts = [{ source: { observationId: 'f2' }, status: 'open' }, { source: { observationId: 'p1' }, status: 'invalidated' }] as Alert[];
  const data = buildPartograph(encounter, rows, alerts, '2026-11-27T06:40:00.000Z');

  it('splits readings by field and marks only alerted points abnormal', () => {
    expect(data.fhr.map((p) => [p.value, p.abnormal])).toEqual([[140, false], [104, true]]);
    expect(data.cervix).toHaveLength(1);
    expect(data.bp[0]).toMatchObject({ systolic: 150, diastolic: 95, abnormal: false });
    expect(data.liquor[0]?.value).toBe('clear');
  });

  it('ignores readings after the ward clock', () => {
    expect(data.fhr.find((p) => p.id === 'future')).toBeUndefined();
  });

  it('labels stage changes, including the start of pushing', () => {
    expect(data.stages.map((s) => s.label)).toEqual(['Second stage', 'Pushing']);
  });

  it('starts on the ward-clock hour at the active first stage and shows at least six hours', () => {
    // First stage 04:00 UTC is 09:30 IST; the chart starts at 09:00 IST.
    expect(new Date(data.start).toISOString()).toBe('2026-11-27T03:30:00.000Z');
    expect(data.end - data.start).toBeGreaterThanOrEqual(6 * 3_600_000);
    expect(data.end).toBeGreaterThan(data.now);
  });
});

describe('chart helpers', () => {
  it('scales linearly and handles a zero-width domain', () => {
    expect(scale([0, 10], [0, 100])(5)).toBe(50);
    expect(scale([5, 5], [10, 20])(5)).toBe(10);
  });

  it('ticks every hour on the ward clock', () => {
    expect(hourTicks(0, 3 * 3_600_000, 0)).toHaveLength(4);
    // In IST the whole hours fall at :30 UTC.
    expect(hourTicks(0, 3 * 3_600_000).map((t) => new Date(t).toISOString().slice(11, 16))).toEqual(['00:30', '01:30', '02:30']);
  });

  it('finds the nearest point', () => {
    expect(nearest([{ t: 0 }, { t: 10 }, { t: 30 }], 18)?.t).toBe(10);
    expect(nearest([], 5)).toBeUndefined();
  });
});

describe('a finished labour viewed days later', () => {
  const born: Encounter = {
    ...encounter, stage: 'birth',
    stageHistory: [...encounter.stageHistory,
      { stage: 'birth', effectiveAt: '2026-11-27T07:00:00.000Z', recordedAt: '', actorId: 'x', pushing: false, reason: null, destination: null, birth: null }],
  };
  const rows = [obs('f1', 'fhr', 140, '2026-11-27T04:30:00.000Z')];
  const elevenDaysLater = '2026-12-08T05:10:00.000Z';

  it('ends two hours after the birth, not at now', () => {
    const d = buildPartograph(born, rows, [], elevenDaysLater);
    expect((d.end - d.start) / 3_600_000).toBeLessThanOrEqual(7);
    expect(d.end).toBeLessThan(Date.parse(elevenDaysLater));
  });

  it('thins time labels and keeps stage labels apart', () => {
    const day = 24 * 3_600_000;
    expect(tickStep(0, 11 * day, 12)).toBe(24);
    expect(tickStep(0, 6 * 3_600_000, 12)).toBe(1);
    expect(labelRows([100, 110, 300, 305], 90)).toEqual([0, 1, 0, 1]);
  });
});
