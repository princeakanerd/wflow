import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { useI18n } from '../i18n';
import { clock, day } from '../lib/format';
import { hourTicks, labelRows, nearest, scale, tickStep, type BPPoint, type PartographData, type Point } from '../lib/partograph';

// The WHO Labour Care Guide as small multiples: one shared time axis, one
// measure per panel (never two y-scales on one plot). Abnormal readings are
// the ones the server alerted on, drawn as a diamond in the status colour
// with text in the tooltip and table, never colour alone.

const LEFT = 64;
const RIGHT = 16;

interface Panel {
  key: string;
  title: string;
  unit: string;
  height: number;
  domain: [number, number];
  ticks: number[];
  band?: [number, number];
  render: (ctx: PanelCtx) => ReactNode;
  points: { id: string; t: number; label: string; shortLabel: string; abnormal: boolean }[];
}

interface PanelCtx {
  x: (t: number) => number;
  y: (v: number) => number;
  hover: string | null;
  setHover: (id: string | null) => void;
}

const S1 = 'var(--chart-s1)';
const S2 = 'var(--chart-s2)';
const ALERT = 'var(--chart-alert)';
const SURFACE = 'var(--chart-surface)';

function Marker({ cx, cy, abnormal, color = S1, focused }: { cx: number; cy: number; abnormal: boolean; color?: string; focused?: boolean }) {
  if (abnormal) {
    return <rect x={cx - 6} y={cy - 6} width={12} height={12} transform={`rotate(45 ${cx} ${cy})`} fill={ALERT} stroke={SURFACE} strokeWidth={2} />;
  }
  return <circle cx={cx} cy={cy} r={focused ? 6 : 4.5} fill={color} stroke={SURFACE} strokeWidth={2} />;
}

function line(points: Point[], x: (t: number) => number, y: (v: number) => number): string {
  return points.map((p, i) => `${i ? 'L' : 'M'}${x(p.t).toFixed(1)} ${y(p.value).toFixed(1)}`).join(' ');
}

function HitTargets({ pts, x, y, onFocus }: { pts: { id: string; t: number; v: number; label: string }[]; x: (t: number) => number; y: (v: number) => number; onFocus: (id: string | null) => void }) {
  return (
    <>
      {pts.map((p) => (
        <circle key={p.id} cx={x(p.t)} cy={y(p.v)} r={12} fill="transparent" tabIndex={0} role="img" aria-label={p.label}
          className="cursor-pointer outline-none focus-visible:stroke-[var(--chart-ink)] focus-visible:stroke-2"
          onFocus={() => onFocus(p.id)} onBlur={() => onFocus(null)} onPointerEnter={() => onFocus(p.id)} onPointerLeave={() => onFocus(null)} />
      ))}
    </>
  );
}

export function Partograph({ data }: { data: PartographData }) {
  const { t, field, fieldShort, value: formatValue } = useI18n();
  const wrap = useRef<HTMLDivElement>(null);
  // Start narrow and grow to the measured width, so the chart never forces
  // its container wider than the screen.
  const [width, setWidth] = useState(320);
  const [hover, setHover] = useState<string | null>(null);
  const [crossT, setCrossT] = useState<number | null>(null);
  const [view, setView] = useState<'chart' | 'table'>('chart');

  useEffect(() => {
    const el = wrap.current;
    if (!el) return;
    const ro = new ResizeObserver(([e]) => e && setWidth(Math.max(320, Math.round(e.contentRect.width))));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  // Inner padding keeps an edge reading clear of the axis labels.
  const x = useMemo(() => scale([data.start, data.end], [LEFT + 14, width - RIGHT - 10]), [data.start, data.end, width]);
  // At most one time label per ~70 px; grid lines on the same hours.
  const step = tickStep(data.start, data.end, Math.floor((width - LEFT - RIGHT) / 70));
  const ticks = hourTicks(data.start, data.end, undefined, step);
  // Day-long steps are labelled with the date, not a row of "00:00".
  const tickLabel = (tm: number) => (step >= 24 ? day(new Date(tm).toISOString()) : clock(new Date(tm).toISOString()));
  const showNow = data.now >= data.start && data.now <= data.end;
  const stages = [...data.stages].filter((s) => s.t >= data.start && s.t <= data.end).sort((a, b) => a.t - b.t);
  const stageRows = labelRows(stages.map((s) => x(s.t)), 90);
  const axisHeight = 30 + Math.max(0, ...stageRows) * 13;

  const stageLabel = (raw: string) => {
    const map: Record<string, string> = {
      Pushing: t('stage.pushing'),
      'Second stage': t('stage.second'),
      Birth: t('stage.birthShort'),
      Transfer: t('stage.transferShort'),
      Closed: t('stage.closed'),
    };
    return map[raw] ?? raw;
  };

  const panels: Panel[] = [
    {
      key: 'fhr', title: field('fhr'), unit: 'bpm', height: 150, domain: [80, 200], ticks: [80, 110, 160, 200], band: [110, 160],
      points: data.fhr.map((p) => ({
        id: p.id, t: p.t, abnormal: p.abnormal,
        label: `${t('chart.ptFhr', { v: p.value, time: clock(p.observedAt) })}${p.abnormal ? t('chart.ptAlertSuffix') : ''}`,
        shortLabel: `${fieldShort('fhr')} ${p.value} bpm${p.abnormal ? t('chart.ptAlertSuffix') : ''}`,
      })),
      render: ({ x, y, hover, setHover }) => (
        <>
          <path d={line(data.fhr, x, y)} fill="none" stroke={S1} strokeWidth={2} strokeLinejoin="round" strokeLinecap="round" />
          {data.fhr.map((p) => <Marker key={p.id} cx={x(p.t)} cy={y(p.value)} abnormal={p.abnormal} focused={hover === p.id} />)}
          <HitTargets pts={data.fhr.map((p) => ({ id: p.id, t: p.t, v: p.value, label: `${t('chart.ptFhr', { v: p.value, time: clock(p.observedAt) })}${p.abnormal ? t('chart.ptAlertSuffix') : ''}` }))} x={x} y={y} onFocus={setHover} />
        </>
      ),
    },
    {
      key: 'cervix', title: field('dilation'), unit: 'cm', height: 120, domain: [4, 10], ticks: [4, 6, 8, 10],
      points: data.cervix.map((p) => ({
        id: p.id, t: p.t, abnormal: p.abnormal,
        label: `${t('chart.ptCervix', { v: p.value, time: clock(p.observedAt) })}${p.abnormal ? t('chart.ptProgressReview') : ''}`,
        shortLabel: `${fieldShort('dilation')} ${p.value} cm${p.abnormal ? t('chart.ptProgressReview') : ''}`,
      })),
      render: ({ x, y, hover, setHover }) => (
        <>
          {data.cervix.map((p) => {
            const cx = x(p.t), cy = y(p.value), s = hover === p.id ? 7 : 5.5;
            const color = p.abnormal ? ALERT : S1;
            // The Labour Care Guide plots cervical dilatation as an X.
            return (
              <g key={p.id} stroke={color} strokeWidth={2.5} strokeLinecap="round">
                <path d={`M${cx - s} ${cy - s}L${cx + s} ${cy + s}M${cx + s} ${cy - s}L${cx - s} ${cy + s}`} />
              </g>
            );
          })}
          <HitTargets pts={data.cervix.map((p) => ({ id: p.id, t: p.t, v: p.value, label: t('chart.ptCervix', { v: p.value, time: clock(p.observedAt) }) }))} x={x} y={y} onFocus={setHover} />
        </>
      ),
    },
    {
      key: 'contractions', title: t('chart.contractionsPer10'), unit: '', height: 90, domain: [0, 6], ticks: [0, 3, 6],
      points: data.contractions.map((p) => ({
        id: p.id, t: p.t, abnormal: p.abnormal,
        label: t('chart.ptContractions', { v: p.value, time: clock(p.observedAt) }),
        shortLabel: `${field('contractions')} ${p.value}/10`,
      })),
      render: ({ x, y, hover, setHover }) => (
        <>
          {data.contractions.map((p) => {
            const w = 14, h = y(0) - y(Math.min(p.value, 6)), cx = x(p.t);
            // Columns: square at the baseline, 4 px rounded top.
            return (
              <path key={p.id} fill={p.abnormal ? ALERT : S1} opacity={hover === p.id ? 1 : 0.85}
                d={`M${cx - w / 2} ${y(0)}V${y(0) - h + 4}Q${cx - w / 2} ${y(0) - h} ${cx - w / 2 + 4} ${y(0) - h}H${cx + w / 2 - 4}Q${cx + w / 2} ${y(0) - h} ${cx + w / 2} ${y(0) - h + 4}V${y(0)}Z`} />
            );
          })}
          <HitTargets pts={data.contractions.map((p) => ({ id: p.id, t: p.t, v: Math.min(p.value, 6) / 2, label: t('chart.ptContractions', { v: p.value, time: clock(p.observedAt) }) }))} x={x} y={y} onFocus={setHover} />
        </>
      ),
    },
    {
      key: 'pulse', title: field('pulse'), unit: 'bpm', height: 100, domain: [40, 160], ticks: [60, 120, 160], band: [60, 120],
      points: data.pulse.map((p) => ({
        id: p.id, t: p.t, abnormal: p.abnormal,
        label: t('chart.ptPulse', { v: p.value, time: clock(p.observedAt) }),
        shortLabel: `${fieldShort('pulse')} ${p.value} bpm`,
      })),
      render: ({ x, y, hover, setHover }) => (
        <>
          <path d={line(data.pulse, x, y)} fill="none" stroke={S1} strokeWidth={2} strokeLinejoin="round" />
          {data.pulse.map((p) => <Marker key={p.id} cx={x(p.t)} cy={y(p.value)} abnormal={p.abnormal} focused={hover === p.id} />)}
          <HitTargets pts={data.pulse.map((p) => ({ id: p.id, t: p.t, v: p.value, label: t('chart.ptPulse', { v: p.value, time: clock(p.observedAt) }) }))} x={x} y={y} onFocus={setHover} />
        </>
      ),
    },
    {
      key: 'bp', title: field('bp'), unit: 'mmHg', height: 120, domain: [50, 180], ticks: [60, 90, 140, 180],
      points: data.bp.map((p) => ({
        id: p.id, t: p.t, abnormal: p.abnormal,
        label: t('chart.ptBp', { sys: p.systolic, dia: p.diastolic, time: clock(p.observedAt) }),
        shortLabel: `${fieldShort('bp')} ${p.systolic}/${p.diastolic}`,
      })),
      render: ({ x, y, hover, setHover }) => (
        <>
          {data.bp.map((p: BPPoint) => {
            const cx = x(p.t);
            return (
              <g key={p.id}>
                <line x1={cx} x2={cx} y1={y(p.systolic)} y2={y(p.diastolic)} stroke="var(--chart-ink-2)" strokeWidth={1.5} />
                <Marker cx={cx} cy={y(p.systolic)} abnormal={p.abnormal} focused={hover === p.id} />
                <Marker cx={cx} cy={y(p.diastolic)} abnormal={p.abnormal} color={S2} focused={hover === p.id} />
              </g>
            );
          })}
          <HitTargets pts={data.bp.map((p) => ({ id: p.id, t: p.t, v: (p.systolic + p.diastolic) / 2, label: t('chart.ptBp', { sys: p.systolic, dia: p.diastolic, time: clock(p.observedAt) }) }))} x={x} y={y} onFocus={setHover} />
        </>
      ),
    },
    {
      key: 'temperature', title: field('temperature'), unit: '°C', height: 80, domain: [35, 40], ticks: [35, 37.5, 40],
      points: data.temperature.map((p) => ({
        id: p.id, t: p.t, abnormal: p.abnormal,
        label: t('chart.ptTemp', { v: p.value, time: clock(p.observedAt) }),
        shortLabel: `${field('temperature')} ${p.value} °C`,
      })),
      render: ({ x, y, hover, setHover }) => (
        <>
          {data.temperature.map((p) => <Marker key={p.id} cx={x(p.t)} cy={y(p.value)} abnormal={p.abnormal} focused={hover === p.id} />)}
          <HitTargets pts={data.temperature.map((p) => ({ id: p.id, t: p.t, v: p.value, label: t('chart.ptTemp', { v: p.value, time: clock(p.observedAt) }) }))} x={x} y={y} onFocus={setHover} />
        </>
      ),
    },
  ];

  const allPoints = panels.flatMap((p) => p.points.map((pt) => ({ ...pt, panel: p.title })));
  const hovered = hover ? allPoints.find((p) => p.id === hover) : undefined;
  const crossPoint = crossT !== null ? nearest(allPoints, crossT) : undefined;
  const readout = hovered ?? crossPoint;
  const readoutAt = readout ? allPoints.filter((p) => p.t === readout.t) : [];

  return (
    <div>
      <div className="mb-3 flex items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-4 text-xs text-ink-soft dark:text-paper-300">
          <span className="flex items-center gap-1.5"><svg width="16" height="10" aria-hidden="true"><line x1="0" x2="16" y1="5" y2="5" stroke={S1} strokeWidth="2" /><circle cx="8" cy="5" r="3" fill={S1} /></svg>{t('chart.reading')}</span>
          <span className="flex items-center gap-1.5"><svg width="12" height="12" aria-hidden="true"><rect x="3" y="3" width="6" height="6" transform="rotate(45 6 6)" fill={ALERT} /></svg>{t('chart.alertedReading')}</span>
          <span className="flex items-center gap-1.5"><svg width="16" height="10" aria-hidden="true"><rect width="16" height="10" fill="var(--chart-band)" /></svg>{t('chart.whoNormalRange')}</span>
          <span className="hidden items-center gap-1.5 sm:flex"><svg width="10" height="10" aria-hidden="true"><circle cx="5" cy="5" r="4" fill={S2} /></svg>{t('chart.diastolic')}</span>
        </div>
        <div role="tablist" aria-label={t('chart.viewAria')} className="flex rounded-full bg-plum-900/5 p-1 text-xs font-semibold dark:bg-white/5">
          {(['chart', 'table'] as const).map((v) => (
            <button key={v} role="tab" aria-selected={view === v} type="button" onClick={() => setView(v)}
              className={view === v ? 'rounded-full bg-white px-3 py-1.5 text-plum-900 shadow-sm dark:bg-plum-700 dark:text-paper-50' : 'px-3 py-1.5 text-ink-soft dark:text-paper-300'}>
              {v === 'chart' ? t('chart.chartTab') : t('chart.tableTab')}
            </button>
          ))}
        </div>
      </div>

      {view === 'table' ? (
        <PartographTable data={data} />
      ) : (
        <div ref={wrap} dir="ltr" className="relative w-full min-w-0" onPointerLeave={() => setCrossT(null)}>
          {panels.map((p) => {
            const top = 22, bottom = 8;
            const y = scale(p.domain, [p.height - bottom, top]);
            return (
              <svg key={p.key} width={width} height={p.height} className="block overflow-visible" role="group" aria-label={`${p.title}${p.unit ? `, ${p.unit}` : ''}`}
                onPointerMove={(e) => {
                  const r = e.currentTarget.getBoundingClientRect();
                  const tm = data.start + ((e.clientX - r.left - LEFT) / (width - LEFT - RIGHT)) * (data.end - data.start);
                  setCrossT(tm);
                }}>
                <text x={0} y={14} className="fill-[var(--chart-ink)] text-[12px] font-semibold">{p.title}</text>
                {p.unit && <text x={0} y={28} className="fill-[var(--chart-ink-2)] text-[10px]">{p.unit}</text>}
                {p.band && <rect x={LEFT} width={width - LEFT - RIGHT} y={y(p.band[1])} height={y(p.band[0]) - y(p.band[1])} fill="var(--chart-band)" />}
                {p.ticks.map((tv) => (
                  <g key={tv}>
                    <line x1={LEFT} x2={width - RIGHT} y1={y(tv)} y2={y(tv)} stroke="var(--chart-grid)" />
                    <text x={LEFT - 8} y={y(tv) + 3.5} textAnchor="end" className="fill-[var(--chart-ink-2)] font-mono text-[10px] tabular-nums">{tv}</text>
                  </g>
                ))}
                {ticks.map((tm) => <line key={tm} x1={x(tm)} x2={x(tm)} y1={top} y2={p.height - bottom} stroke="var(--chart-grid)" />)}
                {stages.map((s) => <line key={s.t + s.label} x1={x(s.t)} x2={x(s.t)} y1={top} y2={p.height - bottom} stroke="var(--chart-s2)" strokeWidth={1.5} />)}
                {showNow && <line x1={x(data.now)} x2={x(data.now)} y1={top} y2={p.height - bottom} stroke="var(--chart-ink)" strokeOpacity={0.5} />}
                {p.points.length === 0 && (
                  <text x={(LEFT + width) / 2} y={(top + p.height) / 2 + 4} textAnchor="middle" className="fill-[var(--chart-ink-2)] text-[11px]">{t('chart.noReadings')}</text>
                )}
                {p.render({ x, y, hover, setHover })}
                {readout && <line x1={x(readout.t)} x2={x(readout.t)} y1={top} y2={p.height - bottom} stroke="var(--chart-ink)" strokeOpacity={0.35} pointerEvents="none" />}
              </svg>
            );
          })}
          <svg width={width} height={axisHeight} className="block" aria-hidden="true">
            {ticks.map((tm) => (
              <text key={tm} x={x(tm)} y={14} textAnchor="middle" className="fill-[var(--chart-ink-2)] font-mono text-[10px]">{tickLabel(tm)}</text>
            ))}
            {showNow && <text x={x(data.now)} y={27} textAnchor="end" className="fill-[var(--chart-ink)] text-[10px] font-semibold">{t('chart.now')}</text>}
            {stages.map((s, i) => (
              <text key={s.t + s.label} x={x(s.t) + 4} y={27 + (stageRows[i] ?? 0) * 13} className="fill-[var(--chart-s2)] text-[10px] font-semibold">{stageLabel(s.label)}</text>
            ))}
          </svg>
          {data.liquor.length > 0 && (
            <div className="mt-1 flex flex-wrap items-center gap-2 pl-1 text-xs">
              <span className="font-semibold text-[var(--chart-ink)]">{field('liquor')}</span>
              {data.liquor.map((l) => (
                <span key={l.id} className={l.abnormal ? 'rounded-full bg-alert-soft px-2 py-0.5 font-semibold text-alert' : 'rounded-full bg-plum-900/5 px-2 py-0.5 dark:bg-white/10'}>
                  {clock(l.observedAt)} · {formatValue('liquor', l.value)}
                </span>
              ))}
            </div>
          )}
          {readout && (
            <div role="status" className="pointer-events-none absolute z-10 min-w-40 rounded-xl bg-plum-950 px-3 py-2 text-xs text-paper-50 shadow-xl"
              style={{ left: Math.min(Math.max(x(readout.t) + 12, 0), width - 180), top: 8 }}>
              <p className="font-mono text-paper-300">{clock(new Date(readout.t).toISOString())}</p>
              {readoutAt.map((r) => (
                <p key={r.id} className="mt-0.5 font-semibold">{r.shortLabel}</p>
              ))}
            </div>
          )}
        </div>
      )}
    </div>
  );
}

function PartographTable({ data }: { data: PartographData }) {
  const { t, fieldShort, field, value: formatValue } = useI18n();
  const rows = [
    ...data.fhr.map((p) => ({ ...p, field: 'fhr', text: formatValue('fhr', p.value) })),
    ...data.cervix.map((p) => ({ ...p, field: 'dilation', text: formatValue('dilation', p.value) })),
    ...data.contractions.map((p) => ({ ...p, field: 'contractions', text: formatValue('contractions', p.value) })),
    ...data.pulse.map((p) => ({ ...p, field: 'pulse', text: formatValue('pulse', p.value) })),
    ...data.bp.map((p) => ({ ...p, field: 'bp', text: `${p.systolic}/${p.diastolic} mmHg` })),
    ...data.temperature.map((p) => ({ ...p, field: 'temperature', text: formatValue('temperature', p.value) })),
    ...data.liquor.map((p) => ({ ...p, field: 'liquor', text: formatValue('liquor', p.value) })),
  ].sort((a, b) => b.t - a.t);
  const label: Record<string, string> = {
    fhr: fieldShort('fhr'),
    dilation: field('dilation'),
    contractions: field('contractions'),
    pulse: fieldShort('pulse'),
    bp: fieldShort('bp'),
    temperature: field('temperature'),
    liquor: field('liquor'),
  };
  return (
    <div className="max-h-[420px] overflow-auto rounded-2xl border border-plum-900/10 dark:border-white/10">
      <table className="w-full text-start text-sm">
        <caption className="sr-only">{t('chart.tableCaption')}</caption>
        <thead className="sticky top-0 bg-paper-100 text-xs uppercase tracking-wider text-ink-soft dark:bg-plum-900 dark:text-paper-300">
          <tr><th className="px-4 py-2.5">{t('chart.colTime')}</th><th className="px-4 py-2.5">{t('chart.colMeasure')}</th><th className="px-4 py-2.5">{t('chart.colValue')}</th><th className="px-4 py-2.5">{t('chart.colStatus')}</th></tr>
        </thead>
        <tbody className="divide-y divide-plum-900/5 dark:divide-white/5">
          {rows.map((r) => (
            <tr key={r.id}>
              <td className="px-4 py-2.5 font-mono tabular-nums" dir="ltr">{clock(r.observedAt)}</td>
              <td className="px-4 py-2.5">{label[r.field]}</td>
              <td className="px-4 py-2.5 font-semibold tabular-nums">{r.text}</td>
              <td className="px-4 py-2.5">{r.abnormal ? <span className="font-semibold text-alert">{t('chart.statusAlert')}</span> : <span className="text-ink-soft">{t('chart.statusNormal')}</span>}</td>
            </tr>
          ))}
          {rows.length === 0 && <tr><td colSpan={4} className="px-4 py-6 text-center text-ink-soft">{t('chart.noReadingsPeriod')}</td></tr>}
        </tbody>
      </table>
    </div>
  );
}
