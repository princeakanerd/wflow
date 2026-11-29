import clsx from 'clsx';
import { useMemo, useState } from 'react';
import { AlertTriangle, Baby, Check, Clock, Sparkle } from '../components/icons';
import { Badge, Button, Dialog, ErrorNote, Field, inputClass } from '../components/ui';
import { useI18n } from '../i18n';
import { post } from '../lib/api';
import { clock, pick } from '../lib/format';
import { buildPartograph } from '../lib/partograph';
import { useAlertEvent, useCapabilities, useReport } from '../lib/queries';
import type { Alert, BedView, Insight, Proposal, ReadbackLine, StageEvent } from '../lib/types';
import { CarePanel } from './CarePanel';
import { Partograph } from './Partograph';
import { usePrefs } from './prefs';

export function BedDetail({ bed, asOf }: { bed: BedView; asOf: string }) {
  const { t, ago, duration, field, stage, value: formatValue, describeError } = useI18n();
  const e = bed.encounter!;
  const report = useReport(e.id);
  const data = useMemo(
    () => (report.data ? buildPartograph(report.data.encounter, report.data.observations, report.data.alerts, asOf) : null),
    [report.data, asOf],
  );
  const alerts = (bed.alerts ?? []).filter((a) => a.status !== 'invalidated').sort((a, b) => Number(b.current) - Number(a.current));
  const reminders = (bed.reminders ?? []).filter((r) => r.status !== 'upcoming');

  return (
    <article aria-labelledby="bed-title" className="space-y-5">
      <header className="flex flex-wrap items-end justify-between gap-4 rounded-[26px] bg-white p-6 shadow-sm dark:bg-plum-900">
        <div>
          <p className="eyebrow text-plum-500 dark:text-marigold-300">{t('common.bed', { n: bed.bed })}</p>
          <h2 id="bed-title" className="font-display text-5xl leading-none text-plum-900 dark:text-paper-50">{e.name}</h2>
          <p className="mt-2 text-ink-soft dark:text-paper-300">
            {[
              e.age && t('bed.years', { n: e.age }),
              e.parity !== null && (e.parity === 0 ? t('bed.firstBaby') : t('bed.para', { n: e.parity })),
              stage(e.stage),
              t('bed.admittedAt', { time: clock(e.admittedAt) }),
            ].filter(Boolean).join(' · ')}
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          {bed.progress && e.stage === 'first' && (
            <Badge tone={bed.progress.reassessmentDue ? 'pending' : 'neutral'} icon={false}>
              {t('bed.cervixFor', { cm: bed.progress.value, duration: duration(bed.progress.elapsedMinutes) })}
              {bed.progress.reassessmentDue ? ` · ${t('bed.reassess')}` : ''}
            </Badge>
          )}
          {e.abha && <Badge tone="info" icon={false}>{t('bed.abhaLinked')}</Badge>}
          <StageActions bed={bed} />
        </div>
      </header>

      {(bed.insights?.length ?? 0) > 0 && <Insights insights={bed.insights!} />}

      {alerts.length > 0 && <AlertList alerts={alerts} />}

      <section aria-label={t('bed.partograph')} className="rounded-[26px] bg-white p-5 shadow-sm dark:bg-plum-900 sm:p-6">
        <div className="mb-2 flex flex-wrap items-baseline justify-between gap-2">
          <h3 className="font-display text-3xl text-plum-900 dark:text-paper-50">{t('bed.partograph')}</h3>
          <p className="text-sm text-ink-soft dark:text-paper-300">{t('bed.partographSub', { time: clock(asOf) })}</p>
        </div>
        {report.error && <ErrorNote>{describeError(report.error)}</ErrorNote>}
        {data ? <Partograph data={data} /> : <div className="h-[600px] animate-pulse rounded-2xl bg-plum-900/5" />}
      </section>

      <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
        <section aria-label={t('bed.dueAndLatestAria')} className="rounded-[26px] bg-white p-5 shadow-sm dark:bg-plum-900">
          <h3 className="font-display text-2xl text-plum-900 dark:text-paper-50">{t('bed.dueNow')}</h3>
          {reminders.length === 0 ? (
            <p className="mt-2 text-sm text-ink-soft dark:text-paper-300">{t('bed.nothingDue')}</p>
          ) : (
            <ul className="mt-3 space-y-2">
              {reminders.map((r) => (
                <li key={r.field} className={clsx('flex items-center justify-between rounded-2xl px-4 py-3', r.status === 'overdue' || r.status === 'initial_required' ? 'bg-pending-soft text-pending' : 'bg-plum-900/5 dark:bg-white/5')}>
                  <span className="flex items-center gap-2 font-semibold"><Clock size={16} />{field(r.field)}</span>
                  <span className="text-sm">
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
          <h3 className="mt-6 font-display text-2xl text-plum-900 dark:text-paper-50">{t('bed.latest')}</h3>
          <dl className="mt-2 grid grid-cols-2 gap-2">
            {Object.values(bed.latest ?? {}).map((o) => (
              <div key={o.id} className="rounded-2xl bg-plum-900/5 px-3 py-2.5 dark:bg-white/5">
                <dt className="text-xs text-ink-soft dark:text-paper-400">{field(o.field)}</dt>
                <dd className="font-semibold tabular-nums">{formatValue(o.field, o.value)}</dd>
                <dd className="text-xs text-ink-soft dark:text-paper-400">{clock(o.observedAt)} · {ago(o.observedAt, asOf)}</dd>
              </div>
            ))}
          </dl>
        </section>
        <CarePanel bed={bed} />
      </div>
    </article>
  );
}

function Insights({ insights }: { insights: Insight[] }) {
  const { language } = usePrefs();
  const { t, duration } = useI18n();
  return (
    <section aria-label={t('bed.sentinelAria')} className="grid grid-cols-1 gap-3 md:grid-cols-2">
      {insights.map((i) => (
        <div key={i.code + (i.alertIds?.join() ?? '')} className={clsx('rounded-[22px] p-5', i.level === 'watch' ? 'bg-marigold-300 text-plum-950' : 'bg-plum-800 text-paper-50')}>
          <p className="eyebrow flex items-center gap-1.5"><Sparkle size={14} /> {i.level === 'watch' ? t('bed.sentinelWatch') : t('bed.sentinelReferral')}</p>
          <p className="mt-2 text-lg font-semibold leading-snug">{pick(i.messages, language)}</p>
          {language !== 'en-IN' && <p className="mt-1 text-sm opacity-75">{i.messages['en-IN']}</p>}
          {i.level === 'watch' && i.thresholdMinutes && (
            <div className="mt-3">
              <div className="h-2 overflow-hidden rounded-full bg-plum-950/15" role="progressbar" aria-valuemin={0} aria-valuemax={i.thresholdMinutes}
                aria-valuenow={Math.round(i.elapsedMinutes ?? 0)} aria-label={t('bed.progressAria')}>
                <div className="h-full rounded-full bg-plum-900" style={{ width: `${Math.min(100, ((i.elapsedMinutes ?? 0) / i.thresholdMinutes) * 100)}%` }} />
              </div>
              <p className="mt-2 text-xs opacity-80">{t('bed.thresholdAt', { duration: duration(i.thresholdMinutes), time: clock(i.thresholdAt) })} · {i.basis}</p>
            </div>
          )}
          {i.source && <p className="mt-2 text-[11px] opacity-70">{t('bed.sourcePrefix', { source: i.source })}</p>}
          {i.level === 'ready' && <p className="mt-2 text-sm opacity-80">{t('bed.sentinelReadyHint')}</p>}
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
    <section aria-label={t('bed.reviewAlerts')} className="rounded-[26px] bg-white p-5 shadow-sm dark:bg-plum-900">
      <h3 className="font-display text-2xl text-plum-900 dark:text-paper-50">{t('bed.reviewAlerts')}</h3>
      {error && <div className="mt-3"><ErrorNote onDismiss={() => setError(null)}>{error}</ErrorNote></div>}
      <ul className="mt-3 space-y-2">
        {alerts.map((a) => {
          const active = a.current && a.status !== 'resolved';
          return (
            <li key={a.id} className={clsx('rounded-2xl p-4', active ? 'bg-alert-soft' : 'bg-plum-900/5 dark:bg-white/5')}>
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div>
                  <p className={clsx('flex items-center gap-2 font-semibold', active ? 'text-alert' : 'text-ink-soft dark:text-paper-300')}>
                    {active ? <AlertTriangle size={18} /> : <Check size={18} />}{alertLabel(a.code)}
                  </p>
                  <p className="mt-0.5 text-sm text-ink-soft dark:text-paper-300">
                    {a.source.field !== 'stage' && `${formatValue(a.source.field, a.source.value)} · `}{t('bed.detectedAt', { time: clock(a.detectedAt) })} · {alertStatus(a.status)}
                    {!a.current && ` · ${t('bed.noLongerCurrent')}`}
                    {a.mutedUntil && ` · ${t('bed.mutedUntil', { time: clock(a.mutedUntil) })}`}
                  </p>
                </div>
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
                <p className="mt-2 text-xs text-ink-soft dark:text-paper-400">
                  {a.actions.map((x) => `${alertAction(x.type)} ${clock(x.recordedAt)}`).join(' · ')}
                </p>
              )}
            </li>
          );
        })}
      </ul>
      <p className="mt-3 text-xs text-ink-soft dark:text-paper-400">{t('bed.alertFootnote')}</p>
    </section>
  );
}

type StageKind = 'second' | 'pushing' | 'birth' | 'closed';

function StageActions({ bed }: { bed: BedView }) {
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
      {kind && <StageDialog bed={bed} kind={kind} onClose={() => setKind(null)} />}
    </>
  );
}

function StageDialog({ bed, kind, onClose }: { bed: BedView; kind: StageKind; onClose: () => void }) {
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
    <Dialog open onClose={onClose} title={title}>
      {done ? (
        <div className="space-y-4">
          <p className="flex items-center gap-2 rounded-2xl bg-ok-soft p-4 font-semibold text-ok"><Check /> {t('bed.savedForBed', { bed: bed.bed, name: e.name })}</p>
          {kind === 'birth' && <p className="text-ink-soft">{t('bed.birthPostpartumHint')}</p>}
          <Button onClick={onClose} className="w-full" size="lg">{t('common.done')}</Button>
        </div>
      ) : proposal ? (
        <div className="space-y-4">
          <Badge tone="pending">{t('bed.readback15s')}</Badge>
          <p className="text-xl leading-snug text-plum-900">{proposal.readback.map((l) => l.text).join(' ')}</p>
          {error && <ErrorNote>{error}</ErrorNote>}
          <div className="grid grid-cols-2 gap-2">
            <Button variant="ok" size="lg" onClick={confirm} loading={busy}><Check /> {t('bed.haanSave')}</Button>
            <Button variant="outline" size="lg" onClick={onClose}>{t('bed.nahi')}</Button>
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
