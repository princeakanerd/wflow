import clsx from 'clsx';
import { useMemo, useState } from 'react';
import { AlertTriangle, Baby, Bed, Check, Clock, Sparkle } from '../components/icons';
import { Badge, Button, Dialog, ErrorNote, Field, inputClass } from '../components/ui';
import { useI18n } from '../i18n';
import { post } from '../lib/api';
import { clock, localizeName, pick } from '../lib/format';
import { buildPartograph } from '../lib/partograph';
import { useAlertEvent, useCapabilities, useReport } from '../lib/queries';
import type { Alert, BedView, Insight, Proposal, ReadbackLine, StageEvent } from '../lib/types';
import { CarePanel } from './CarePanel';
import { Partograph } from './Partograph';
import { usePrefs } from './prefs';

type DetailTab = 'chart' | 'vitals' | 'care';

export function BedDetail({ bed, asOf }: { bed: BedView; asOf: string }) {
  const { language } = usePrefs();
  const { t, ago, duration, field, fieldShort, stage, value: formatValue, describeError } = useI18n();
  const e = bed.encounter!;
  const report = useReport(e.id);
  const [tab, setTab] = useState<DetailTab>('chart');
  const data = useMemo(
    () => (report.data ? buildPartograph(report.data.encounter, report.data.observations, report.data.alerts, asOf) : null),
    [report.data, asOf],
  );
  const alerts = (bed.alerts ?? []).filter((a) => a.status !== 'invalidated').sort((a, b) => Number(b.current) - Number(a.current));
  const reminders = (bed.reminders ?? []).filter((r) => r.status !== 'upcoming');
  const born = e.stageHistory.some((s) => s.stage === 'birth');

  const snapshotFields = ['fhr', 'dilation', 'bp', 'pulse'] as const;

  return (
    <article aria-labelledby="bed-title" className="space-y-4">
      <header className="flex flex-wrap items-center justify-between gap-3 rounded-[22px] border border-plum-900/10 bg-white px-5 py-4 shadow-xs dark:border-white/10 dark:bg-plum-900">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2.5">
            <span className="inline-flex items-center gap-1.5 rounded-full bg-plum-800 px-3 py-1 font-mono text-xs font-bold uppercase tracking-wider text-marigold-300 dark:bg-marigold-400 dark:text-plum-950">
              <Bed size={13} />
              {t('common.bed', { n: bed.bed })}
            </span>
            <h1 id="bed-title" className="font-display text-3xl leading-none text-plum-900 dark:text-paper-50 sm:text-4xl">
              {localizeName(e.name, language)}
            </h1>
          </div>
          <div className="mt-2 flex flex-wrap items-center gap-x-2 gap-y-1.5 text-sm text-ink-soft dark:text-paper-300">
            <span>
              {[
                e.age && t('bed.years', { n: e.age }),
                e.parity !== null && (e.parity === 0 ? t('bed.firstBaby') : t('bed.para', { n: e.parity })),
                stage(e.stage),
                t('bed.admittedAt', { time: clock(e.admittedAt) }),
              ].filter(Boolean).join(' · ')}
            </span>
            {bed.progress && e.stage === 'first' && (
              <Badge tone={bed.progress.reassessmentDue ? 'pending' : 'neutral'} icon={false}>
                {t('bed.cervixFor', { cm: bed.progress.value, duration: duration(bed.progress.elapsedMinutes) })}
                {bed.progress.reassessmentDue ? ` · ${t('bed.reassess')}` : ''}
              </Badge>
            )}
            {e.abha && <Badge tone="info" icon={false}>{t('bed.abhaLinked')}</Badge>}
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <StageActions bed={bed} onBirthDone={() => setTab('care')} />
        </div>
      </header>

      {/* The values alone; when each was taken sits beside them, not in the cards. */}
      <div className="grid gap-2.5 lg:grid-cols-[minmax(0,1fr)_15rem]">
        <dl className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
          {snapshotFields.map((f) => {
            const o = bed.latest?.[f];
            return (
              <div key={f} className="rounded-2xl border border-plum-900/8 bg-white px-4 py-3 dark:border-white/10 dark:bg-plum-900">
                <dt className="truncate text-[11px] font-medium uppercase tracking-wide text-ink-soft dark:text-paper-300">{field(f)}</dt>
                <dd className="mt-1.5 text-xl font-bold tabular-nums leading-none text-plum-900 dark:text-paper-50">
                  {o ? formatValue(o.field, o.value) : <span className="font-normal text-ink-soft dark:text-paper-400">—</span>}
                </dd>
              </div>
            );
          })}
        </dl>
        <section aria-label={t('bed.lastRecorded')} className="rounded-2xl border border-plum-900/8 bg-white px-4 py-3 dark:border-white/10 dark:bg-plum-900">
          <h2 className="text-[11px] font-medium uppercase tracking-wide text-ink-soft dark:text-paper-300">{t('bed.lastRecorded')}</h2>
          <dl className="mt-1.5 space-y-1 text-xs">
            {snapshotFields.map((f) => {
              const o = bed.latest?.[f];
              return (
                <div key={f} className="flex justify-between gap-2">
                  <dt className="truncate text-ink-soft dark:text-paper-300">{fieldShort(f)}</dt>
                  <dd className="shrink-0 tabular-nums text-plum-900 dark:text-paper-100" title={o ? clock(o.observedAt) : undefined}>
                    {o ? ago(o.observedAt, asOf) : t('bed.neverRecorded')}
                  </dd>
                </div>
              );
            })}
          </dl>
        </section>
      </div>

      {(bed.insights?.length ?? 0) > 0 && <Insights insights={bed.insights!} />}

      {alerts.length > 0 && <AlertList alerts={alerts} />}

      <div role="tablist" aria-label={localizeName(e.name, language)} className="no-print flex flex-wrap gap-1.5 rounded-2xl bg-plum-900/[0.06] p-1.5 dark:bg-white/5">
        {([
          { id: 'chart' as const, label: t('bed.partograph'), count: 0 },
          { id: 'vitals' as const, label: t('bed.tabVitals'), count: reminders.length },
          { id: 'care' as const, label: t('care.title'), count: 0, highlight: born },
        ]).map((item) => {
          const active = tab === item.id;
          return (
            <button
              key={item.id}
              type="button"
              role="tab"
              aria-selected={active}
              onClick={() => setTab(item.id)}
              className={clsx(
                'flex min-h-10 flex-1 items-center justify-center gap-2 rounded-xl px-4 text-sm font-semibold transition',
                active
                  ? 'bg-white text-plum-900 shadow-xs dark:bg-plum-800 dark:text-paper-50'
                  : 'text-ink-soft hover:text-plum-900 dark:text-paper-300 dark:hover:text-paper-50',
              )}
            >
              <span>{item.label}</span>
              {item.count > 0 && (
                <span className={clsx('rounded-full px-2 py-0.5 font-mono text-[11px] font-bold leading-none',
                  active ? 'bg-marigold-300 text-plum-950' : 'bg-plum-900/10 text-plum-800 dark:bg-white/10 dark:text-paper-200')}>
                  {item.count}
                </span>
              )}
              {item.highlight && !active && (
                <span className="size-2 rounded-full bg-marigold-500" aria-hidden="true" />
              )}
            </button>
          );
        })}
      </div>

      {tab === 'chart' && (
        <section aria-label={t('bed.partograph')} className="rounded-[22px] border border-plum-900/8 bg-white p-4 shadow-xs dark:border-white/10 dark:bg-plum-900 sm:p-5">
          <div className="mb-2 flex flex-wrap items-baseline justify-between gap-2">
            <h2 className="font-display text-2xl text-plum-900 dark:text-paper-50">{t('bed.partograph')}</h2>
            <p className="text-xs text-ink-soft dark:text-paper-300">{t('bed.partographSub', { time: clock(asOf) })}</p>
          </div>
          {report.error && <ErrorNote>{describeError(report.error)}</ErrorNote>}
          {data ? <Partograph data={data} /> : <div className="h-[580px] animate-pulse rounded-xl bg-plum-900/5" />}
        </section>
      )}

      {tab === 'vitals' && (
        <section aria-label={t('bed.dueAndLatestAria')} className="rounded-[22px] border border-plum-900/8 bg-white p-5 shadow-xs dark:border-white/10 dark:bg-plum-900">
          <h2 className="font-display text-2xl text-plum-900 dark:text-paper-50">{t('bed.dueNow')}</h2>
          {reminders.length === 0 ? (
            <p className="mt-1.5 text-sm text-ink-soft dark:text-paper-300">{t('bed.nothingDue')}</p>
          ) : (
            <ul className="mt-3 space-y-2">
              {reminders.map((r) => (
                <li key={r.field} className={clsx('flex items-center justify-between rounded-xl px-4 py-2.5 text-sm', r.status === 'overdue' || r.status === 'initial_required' ? 'bg-pending-soft text-pending' : 'bg-plum-900/[0.04] dark:bg-white/5')}>
                  <span className="flex items-center gap-2 font-semibold"><Clock size={15} />{field(r.field)}</span>
                  <span className="text-xs font-medium">
                    {r.status === 'initial_required'
                      ? t('bed.neverRecorded')
                      : r.status === 'overdue'
                        ? t('bed.overdueBy', { duration: duration(r.overdueMinutes) })
                        : r.status === 'due'
                          ? t('reminderStatus.due')
                          : r.status === 'deferred'
                            ? t('reminderStatus.deferred')
                            : r.status}
                  </span>
                </li>
              ))}
            </ul>
          )}
          <h2 className="mt-6 font-display text-2xl text-plum-900 dark:text-paper-50">{t('bed.latest')}</h2>
          <dl className="mt-2.5 grid grid-cols-2 gap-2.5 sm:grid-cols-3">
            {Object.values(bed.latest ?? {}).map((o) => (
              <div key={o.id} className="rounded-xl bg-plum-900/[0.035] px-3.5 py-2.5 dark:bg-white/5">
                <dt className="truncate text-xs text-ink-soft dark:text-paper-300">{field(o.field)}</dt>
                <dd className="mt-0.5 text-lg font-semibold tabular-nums">{formatValue(o.field, o.value)}</dd>
                <dd className="text-xs text-ink-soft dark:text-paper-300" title={clock(o.observedAt)}>{ago(o.observedAt, asOf)}</dd>
              </div>
            ))}
          </dl>
        </section>
      )}

      {tab === 'care' && <CarePanel bed={bed} />}

      {(report.data?.notes?.length ?? 0) > 0 && (
        <section aria-label={t('bed.notes')} className="rounded-[22px] border border-plum-900/8 bg-white p-5 shadow-xs dark:border-white/10 dark:bg-plum-900">
          <h2 className="font-display text-2xl text-plum-900 dark:text-paper-50">{t('bed.notes')}</h2>
          <ul className="mt-3 space-y-2">
            {[...(report.data?.notes ?? [])].reverse().map((n) => (
              <li key={n.id} className="rounded-xl bg-plum-900/[0.035] px-4 py-2.5 dark:bg-white/5">
                <p lang={n.language} className="text-base leading-snug">{n.text}</p>
                <p className="mt-0.5 text-xs text-ink-soft dark:text-paper-300" title={clock(n.createdAt)}>{ago(n.createdAt, asOf)}</p>
              </li>
            ))}
          </ul>
        </section>
      )}
    </article>
  );
}

function Insights({ insights }: { insights: Insight[] }) {
  const { language } = usePrefs();
  const { t, duration } = useI18n();
  return (
    <section aria-label={t('bed.sentinelAria')} className={clsx('grid grid-cols-1 gap-3', insights.length > 1 && 'md:grid-cols-2')}>
      {insights.map((i) => (
        <div key={i.code + (i.alertIds?.join() ?? '')} className={clsx('rounded-2xl border p-4', i.level === 'watch' ? 'border-marigold-600/20 bg-marigold-300 text-plum-950' : 'border-plum-700 bg-plum-800 text-paper-50')}>
          <p className="eyebrow flex items-center gap-1.5"><Sparkle size={13} /> {i.level === 'watch' ? t('bed.sentinelWatch') : t('bed.sentinelReferral')}</p>
          <p className="mt-1.5 text-base font-semibold leading-snug" title={i.source ? t('bed.sourcePrefix', { source: i.source }) : undefined}>{pick(i.messages, language)}</p>
          {i.level === 'watch' && i.thresholdMinutes && (
            <div className="mt-2.5">
              <div className="h-1.5 overflow-hidden rounded-full bg-plum-950/15" role="progressbar" aria-valuemin={0} aria-valuemax={i.thresholdMinutes}
                aria-valuenow={Math.round(i.elapsedMinutes ?? 0)} aria-label={t('bed.progressAria')}>
                <div className="h-full rounded-full bg-plum-900" style={{ width: `${Math.min(100, ((i.elapsedMinutes ?? 0) / i.thresholdMinutes) * 100)}%` }} />
              </div>
              <p className="mt-1.5 text-xs opacity-85" title={i.basis}>{t('bed.thresholdAt', { duration: duration(i.thresholdMinutes), time: clock(i.thresholdAt) })}</p>
            </div>
          )}
          {i.level === 'ready' && <p className="mt-1.5 text-xs opacity-85">{t('bed.sentinelReadyHint')}</p>}
        </div>
      ))}
    </section>
  );
}

function AlertList({ alerts }: { alerts: Alert[] }) {
  const { t, alert: alertLabel, alertStatus, alertAction, value: formatValue, describeError } = useI18n();
  const caps = useCapabilities();
  const event = useAlertEvent();
  const [error, setError] = useState<string | null>(null);
  const reviewer = caps.data?.actor.role === 'reviewer';
  const act = (alert: Alert, type: string, extra: { note?: string; minutes?: number; recipient?: string } = {}) =>
    event.mutate({ alert, type, ...extra }, { onError: (e) => setError(describeError(e)), onSuccess: () => setError(null) });

  return (
    <section aria-label={t('bed.reviewAlerts')} className="rounded-2xl border border-alert/20 bg-white p-4 dark:border-alert/30 dark:bg-plum-900">
      <div className="flex items-center justify-between gap-2">
        <h3 className="font-display text-xl text-plum-900 dark:text-paper-50">{t('bed.reviewAlerts')}</h3>
        <span className="rounded-full bg-alert-soft px-2 py-0.5 font-mono text-xs font-semibold text-alert">{alerts.length}</span>
      </div>
      {error && <div className="mt-2.5"><ErrorNote onDismiss={() => setError(null)}>{error}</ErrorNote></div>}
      <ul className="mt-2.5 space-y-2">
        {alerts.map((a) => {
          const active = a.current && a.status !== 'resolved';
          return (
            <li key={a.id} className={clsx('rounded-xl p-3', active ? 'bg-alert-soft' : 'bg-plum-900/[0.04] dark:bg-white/5')}>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="min-w-0">
                  <p className={clsx('flex items-center gap-2 text-sm font-semibold', active ? 'text-alert' : 'text-ink-soft dark:text-paper-300')}>
                    {active ? <AlertTriangle size={16} /> : <Check size={16} />}{alertLabel(a.code)}
                  </p>
                  <p className="mt-0.5 text-xs text-ink-soft dark:text-paper-300">
                    {a.source.field !== 'stage' && <span className="font-semibold text-plum-900 dark:text-paper-100">{formatValue(a.source.field, a.source.value)} </span>}
                    {!a.current ? t('bed.noLongerCurrent') : a.mutedUntil ? t('bed.mutedUntil', { time: clock(a.mutedUntil) }) : alertStatus(a.status)}
                  </p>
                </div>
                <span className="ms-auto font-mono text-[11px] tabular-nums text-ink-soft dark:text-paper-400" title={t('bed.detectedAt', { time: clock(a.detectedAt) })}>{clock(a.detectedAt)}</span>
                {active && (
                  <div className="flex flex-wrap gap-1.5">
                    {a.status === 'open' && <Button size="sm" variant="plum" onClick={() => act(a, 'acknowledge')}>{t('common.acknowledge')}</Button>}
                    <Button size="sm" variant="danger" onClick={() => act(a, 'doctor_informed', { recipient: t('bed.dutyDoctor') })}>{t('bed.doctorInformed')}</Button>
                    <Button size="sm" variant="outline" onClick={() => act(a, a.mutedUntil ? 'unmute' : 'mute', a.mutedUntil ? {} : { minutes: 10 })}>
                      {a.mutedUntil ? t('bed.unmute') : t('bed.mute10')}
                    </Button>
                    {reviewer && <Button size="sm" variant="ok" onClick={() => {
                      const note = window.prompt(t('bed.resolutionPrompt'));
                      if (note) act(a, 'resolve', { note });
                    }}>{t('bed.resolve')}</Button>}
                  </div>
                )}
              </div>
              {a.actions.length > 0 && (
                <p className="mt-1.5 text-[11px] text-ink-soft dark:text-paper-400">
                  {alertAction(a.actions[a.actions.length - 1]!.type)}
                </p>
              )}
            </li>
          );
        })}
      </ul>
      <p className="mt-2.5 text-[11px] text-ink-soft dark:text-paper-400">{t('bed.alertFootnote')}</p>
    </section>
  );
}

type StageKind = 'second' | 'pushing' | 'birth' | 'closed';

function StageActions({ bed, onBirthDone }: { bed: BedView; onBirthDone?: () => void }) {
  const { t } = useI18n();
  const e = bed.encounter!;
  const [kind, setKind] = useState<StageKind | null>(null);
  const options: { k: StageKind; label: string }[] = [];
  if (e.stage === 'first' || e.stage === 'admission') options.push({ k: 'second', label: t('bed.stageSecond') });
  if (e.stage === 'second' && !e.pushingStartedAt) options.push({ k: 'pushing', label: t('bed.stagePushing') });
  if (['first', 'second', 'admission'].includes(e.stage)) options.push({ k: 'birth', label: t('bed.stageBirth') });
  if (e.stage === 'birth') options.push({ k: 'closed', label: t('bed.stageClose') });
  return (
    <>
      {options.map((o) => (
        <Button key={o.k} size="sm" variant={o.k === 'birth' ? 'primary' : 'outline'} onClick={() => setKind(o.k)} className="dark:text-paper-50">
          {o.k === 'birth' && <Baby size={16} />}{o.label}
        </Button>
      ))}
      {kind && (
        <StageDialog
          bed={bed}
          kind={kind}
          onClose={(completed) => {
            const wasBirth = kind === 'birth';
            setKind(null);
            if (completed && wasBirth) onBirthDone?.();
          }}
        />
      )}
    </>
  );
}

function StageDialog({ bed, kind, onClose }: { bed: BedView; kind: StageKind; onClose: (completed?: boolean) => void }) {
  const { sessionId, language } = usePrefs();
  const { t, describeError } = useI18n();
  const e = bed.encounter!;
  const [sex, setSex] = useState<'female' | 'male' | 'unknown'>('unknown');
  const [cry, setCry] = useState<'cried' | 'did_not_cry' | 'unknown'>('cried');
  const [mode, setMode] = useState(() => t('bed.modeSpontaneous'));
  const [proposal, setProposal] = useState<{ proposal: Proposal; readback: ReadbackLine[] } | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState(false);

  const stageChange: Partial<StageEvent> & { stage: string } =
    kind === 'pushing' ? { stage: 'second', pushing: true }
      : kind === 'birth' ? { stage: 'birth', birth: { sex, cry, mode } }
        : { stage: kind };

  async function propose() {
    setBusy(true);
    setError(null);
    try {
      const body = kind === 'closed'
        ? { kind: 'stage', sessionId, encounterId: e.id, expectedRevision: e.revision, stageChange }
        : { kind: 'stage', sessionId, bed: bed.bed, stageChange };
      const res = await post<{ proposal: Proposal; readback: Record<string, ReadbackLine[]> }>('/proposals', body);
      const armed = await post<{ proposal: Proposal }>(`/proposals/${res.proposal.id}/arm`, { sessionId: res.proposal.sessionId, version: res.proposal.version });
      setProposal({ proposal: armed.proposal, readback: res.readback[language] ?? res.readback['en-IN'] ?? [] });
    } catch (err) {
      setError(describeError(err));
    } finally {
      setBusy(false);
    }
  }

  async function confirm() {
    if (!proposal) return;
    setBusy(true);
    try {
      await post(`/proposals/${proposal.proposal.id}/confirm`, { sessionId: proposal.proposal.sessionId, version: proposal.proposal.version, verifiedExceptions: false });
      setDone(true);
    } catch (err) {
      setError(describeError(err));
    } finally {
      setBusy(false);
    }
  }

  const title = {
    second: t('bed.stageStartSecond'),
    pushing: t('bed.stagePushing'),
    birth: t('bed.stageBirth'),
    closed: t('bed.stageClose'),
  }[kind];
  return (
    <Dialog open onClose={() => onClose(done)} title={title}>
      {done ? (
        <div className="space-y-4">
          <p className="flex items-center gap-2 rounded-2xl bg-ok-soft p-4 font-semibold text-ok"><Check /> {t('bed.savedForBed', { bed: bed.bed, name: e.name })}</p>
          {kind === 'birth' && <p className="text-ink-soft">{t('bed.birthPostpartumHint')}</p>}
          <Button onClick={() => onClose(true)} className="w-full" size="lg">{t('common.done')}</Button>
        </div>
      ) : proposal ? (
        <div className="space-y-4">
          <Badge tone="pending">{t('bed.readback15s')}</Badge>
          <p className="text-xl leading-snug text-plum-900">{proposal.readback.map((l) => l.text).join(' ')}</p>
          {error && <ErrorNote>{error}</ErrorNote>}
          <div className="grid grid-cols-2 gap-2">
            <Button variant="ok" size="lg" onClick={confirm} loading={busy}><Check /> {t('bed.haanSave')}</Button>
            <Button variant="outline" size="lg" onClick={() => onClose(false)}>{t('bed.nahi')}</Button>
          </div>
        </div>
      ) : (
        <form className="space-y-4" onSubmit={(ev) => { ev.preventDefault(); void propose(); }}>
          <p className="text-ink-soft">{t('bed.stageReadbackIntro', { bed: bed.bed, name: e.name })}</p>
          {kind === 'birth' && (
            <>
              <fieldset>
                <legend className="mb-1.5 text-sm font-semibold text-plum-900">{t('bed.baby')}</legend>
                <div className="grid grid-cols-3 gap-2">
                  {(['female', 'male', 'unknown'] as const).map((s) => (
                    <button key={s} type="button" aria-pressed={sex === s} onClick={() => setSex(s)}
                      className={clsx('min-h-12 rounded-2xl border', sex === s ? 'border-plum-800 bg-plum-800 text-paper-50' : 'border-plum-900/15 bg-white')}>
                      {s === 'female' ? t('bed.girl') : s === 'male' ? t('bed.boy') : t('bed.notRecorded')}
                    </button>
                  ))}
                </div>
              </fieldset>
              <fieldset>
                <legend className="mb-1.5 text-sm font-semibold text-plum-900">{t('bed.firstCry')}</legend>
                <div className="grid grid-cols-3 gap-2">
                  {(['cried', 'did_not_cry', 'unknown'] as const).map((c) => (
                    <button key={c} type="button" aria-pressed={cry === c} onClick={() => setCry(c)}
                      className={clsx('min-h-12 rounded-2xl border', cry === c ? 'border-plum-800 bg-plum-800 text-paper-50' : 'border-plum-900/15 bg-white')}>
                      {c === 'cried' ? t('bed.cried') : c === 'did_not_cry' ? t('bed.didNotCry') : t('bed.notRecorded')}
                    </button>
                  ))}
                </div>
              </fieldset>
              <Field label={t('bed.modeOfBirth')}><input className={inputClass} value={mode} onChange={(ev) => setMode(ev.target.value)} /></Field>
            </>
          )}
          {error && <ErrorNote>{error}</ErrorNote>}
          <Button type="submit" size="lg" className="w-full" loading={busy}>{t('bed.readBack')}</Button>
        </form>
      )}
    </Dialog>
  );
}
