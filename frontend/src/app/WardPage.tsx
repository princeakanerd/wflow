import clsx from 'clsx';
import { useEffect } from 'react';
import { useNavigate, useParams } from 'react-router';
import { AlertTriangle, Bed, Clock, Mic, Sparkle } from '../components/icons';
import { ErrorNote } from '../components/ui';
import { useI18n } from '../i18n';
import { clock, pick } from '../lib/format';
import { useNotifications, useWard } from '../lib/queries';
import type { BedView } from '../lib/types';
import { BedDetail } from './BedDetail';
import { usePrefs } from './prefs';
import { VoiceDock } from './VoiceDock';

export function WardPage() {
  const { t, describeError } = useI18n();
  const ward = useWard();
  const params = useParams();
  const navigate = useNavigate();
  const beds = ward.data?.beds ?? [];
  const firstOccupied = beds.find((b) => b.encounter)?.bed ?? 1;
  const selected = Number(params.bed ?? firstOccupied);
  const bed = beds.find((b) => b.bed === selected);

  useEffect(() => {
    document.title = t('ward.docTitle');
  }, [t]);

  return (
    <div className="grid grid-cols-1 gap-5 p-4 sm:p-6 xl:grid-cols-[minmax(0,1fr)_400px]">
      <div className="min-w-0 space-y-5">
        {ward.error && <ErrorNote>{describeError(ward.error)}</ErrorNote>}
        <section aria-label={t('ward.bedsAria')}>
          <h1 className="sr-only">{t('app.labourWard')}</h1>
          <div className="grid grid-cols-2 gap-3 md:grid-cols-3 2xl:grid-cols-6">
            {ward.isLoading && Array.from({ length: 6 }, (_, i) => <div key={i} className="h-36 animate-pulse rounded-[22px] bg-plum-900/5" />)}
            {beds.map((b) => (
              <BedTile key={b.bed} bed={b} asOf={ward.data!.asOf} selected={b.bed === selected} onSelect={() => navigate(`/app/bed/${b.bed}`)} />
            ))}
          </div>
        </section>
        {bed?.encounter ? (
          <BedDetail bed={bed} asOf={ward.data!.asOf} />
        ) : ward.data ? (
          <div className="rounded-[26px] border border-dashed border-plum-900/15 p-10 text-center text-ink-soft dark:border-white/15 dark:text-paper-300">
            {t('ward.bedEmptySentence', { n: selected })}
          </div>
        ) : null}
      </div>
      <aside id="voice-dock" className="scroll-mt-20 space-y-5 xl:sticky xl:top-20 xl:self-start" aria-label={t('ward.voiceAndAlertsAria')}>
        <VoiceDock onBed={(b) => navigate(`/app/bed/${b}`)} />
        <NotificationsPanel />
      </aside>
      {/* On phones the voice control stays one tap away (UI-001). */}
      <a href="#voice-dock" onClick={() => setTimeout(() => document.getElementById('command')?.focus(), 350)}
        className="no-print fixed bottom-20 right-4 z-30 flex h-14 items-center gap-2 rounded-full bg-marigold-500 px-5 font-semibold text-plum-950 shadow-[0_18px_40px_-12px_rgb(23_7_18/0.6)] xl:hidden">
        <Mic size={20} /> {t('ward.chartByVoice')}
      </a>
    </div>
  );
}

function bedState(b: BedView) {
  const fhr = b.reminders?.find((r) => r.field === 'fhr');
  const openAlerts = (b.alerts ?? []).filter((a) => a.current && a.status !== 'resolved' && a.status !== 'invalidated');
  const watch = (b.insights ?? []).find((i) => i.level === 'watch');
  return { fhr, openAlerts, watch, pending: b.pendingCount ?? 0 };
}

function BedTile({ bed, asOf, selected, onSelect }: { bed: BedView; asOf: string; selected: boolean; onSelect: () => void }) {
  const { t, ago, duration, stage } = useI18n();
  const e = bed.encounter;
  if (!e) {
    return (
      <button type="button" onClick={onSelect} aria-pressed={selected}
        className={clsx('flex min-h-36 flex-col items-start justify-between rounded-[22px] border border-dashed p-4 text-start text-ink-soft dark:text-paper-400',
          selected ? 'border-plum-700' : 'border-plum-900/15 dark:border-white/15')}>
        <span className="flex items-center gap-1.5 text-sm font-semibold"><Bed size={16} /> {t('common.bed', { n: bed.bed })}</span>
        <span className="text-sm">{t('ward.empty')}</span>
      </button>
    );
  }
  const { fhr, openAlerts, watch } = bedState(bed);
  const latestFHR = bed.latest?.fhr;
  const dilation = bed.latest?.dilation;
  const overdue = fhr?.status === 'overdue' || fhr?.status === 'initial_required';
  const alert = openAlerts.length > 0;
  return (
    <button type="button" onClick={onSelect} aria-pressed={selected}
      className={clsx('relative flex min-h-36 flex-col justify-between gap-2 overflow-hidden rounded-[22px] p-4 text-start transition',
        selected ? 'bg-plum-800 text-paper-50 shadow-xl' : 'bg-white shadow-sm hover:shadow-md dark:bg-plum-900 dark:text-paper-50',
        alert && !selected && 'ring-2 ring-alert')}>
      {alert && <span className="absolute inset-x-0 top-0 h-1.5 bg-alert" aria-hidden="true" />}
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <p className={clsx('text-xs font-semibold', selected ? 'text-marigold-300' : 'text-plum-500 dark:text-marigold-300')}>{t('common.bed', { n: bed.bed })}</p>
          <p className="truncate text-lg font-semibold">{e.name}</p>
        </div>
        <span className={clsx('shrink-0 rounded-full px-2 py-0.5 text-[11px] font-semibold', selected ? 'bg-white/15' : 'bg-plum-900/5 dark:bg-white/10')}>
          {e.stage === 'first' && dilation ? `${dilation.value} cm` : stage(e.stage)}
        </span>
      </div>
      <div>
        <p className="text-2xl font-semibold tabular-nums leading-none">
          {latestFHR ? <>{String(latestFHR.value)} <span className="text-sm font-normal opacity-70">bpm</span></> : <span className="text-base font-normal opacity-70">{t('ward.noFhrYet')}</span>}
        </p>
        <p className={clsx('mt-1 text-xs', selected ? 'text-paper-300' : 'text-ink-soft dark:text-paper-400')}>
          {latestFHR ? `${clock(latestFHR.observedAt)} · ${ago(latestFHR.observedAt, asOf)}` : ''}
        </p>
      </div>
      <div className="flex flex-wrap gap-1">
        {alert && <Chip tone="alert"><AlertTriangle size={12} />{openAlerts.length > 1 ? t('ward.alertMany', { n: openAlerts.length }) : t('ward.alertOne', { n: openAlerts.length })}</Chip>}
        {overdue && <Chip tone="pending"><Clock size={12} />{fhr?.status === 'initial_required' ? t('ward.fhrNeeded') : t('ward.fhrOverdue', { m: Math.round(fhr!.overdueMinutes) })}</Chip>}
        {fhr?.status === 'due' && <Chip tone="pending"><Clock size={12} />{t('ward.fhrDue')}</Chip>}
        {watch && <Chip tone="info"><Sparkle size={12} />{duration(watch.remainingMinutes ?? 0)}</Chip>}
      </div>
    </button>
  );
}

function Chip({ tone, children }: { tone: 'alert' | 'pending' | 'info'; children: React.ReactNode }) {
  const cls = { alert: 'bg-alert text-white', pending: 'bg-marigold-300 text-plum-950', info: 'bg-info-soft text-info' }[tone];
  return <span className={clsx('inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-semibold', cls)}>{children}</span>;
}

function NotificationsPanel() {
  const notes = useNotifications();
  const { language } = usePrefs();
  const { t } = useI18n();
  const alerts = notes.data?.alerts ?? [];
  return (
    <section aria-label={t('ward.spokenAlertsAria')} className="rounded-[26px] bg-white p-5 shadow-sm dark:bg-plum-900">
      <div className="mb-3 flex items-center justify-between">
        <h2 className="font-display text-2xl text-plum-900 dark:text-paper-50">{t('ward.alertsToSpeak')}</h2>
        <span className="rounded-full bg-plum-900/5 px-2.5 py-1 text-xs font-semibold dark:bg-white/10">{alerts.length}</span>
      </div>
      {alerts.length === 0 ? (
        <p className="text-sm text-ink-soft dark:text-paper-300">{t('ward.noAlerts')}</p>
      ) : (
        <ul className="space-y-2" aria-live="assertive">
          {alerts.map((a) => (
            <li key={a.alertId + a.alertVersion} className="flex gap-3 rounded-2xl bg-alert-soft p-3 text-alert">
              <AlertTriangle className="mt-0.5 shrink-0" size={18} />
              <span>
                <span className="block font-semibold">{pick(a.messages, language)}</span>
                {language !== 'en-IN' && <span className="mt-0.5 block text-xs">{a.message}</span>}
                <span className="mt-1 block text-xs">{t('ward.dueBedMeta', { time: clock(a.dueAt), bed: a.bed })}</span>
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
