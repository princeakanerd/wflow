import clsx from 'clsx';
import { useEffect } from 'react';
import { useNavigate, useParams } from 'react-router';
import { AlertTriangle, ArrowLeft, ArrowRight, Bed, Clock, Mic } from '../components/icons';
import { Badge, ErrorNote } from '../components/ui';
import { useI18n } from '../i18n';
import { clock, isBP, localizeName, pick } from '../lib/format';
import { useNotifications, useWard } from '../lib/queries';
import type { BedView, Reminder } from '../lib/types';
import { BedDetail } from './BedDetail';
import { usePrefs } from './prefs';
import { VoiceDock } from './VoiceDock';

export function WardPage() {
  const { t, describeError } = useI18n();
  const ward = useWard();
  const params = useParams();
  const navigate = useNavigate();
  const beds = ward.data?.beds ?? [];
  const selectedBedNumber = params.bed ? Number(params.bed) : null;
  const selectedBed = selectedBedNumber !== null ? beds.find((b) => b.bed === selectedBedNumber) : undefined;
  const isOverview = selectedBedNumber === null;

  const occupiedCount = beds.filter((b) => b.encounter).length;
  const emptyCount = Math.max(0, beds.length - occupiedCount);
  const totalAlerts = beds.reduce(
    (sum, b) => sum + openAlertCount(b),
    0,
  );

  useEffect(() => {
    document.title = t('ward.docTitle');
  }, [t]);

  return (
    <div
      className={clsx(
        'mx-auto grid max-w-[1600px] grid-cols-1 gap-5 p-4 sm:px-6 sm:py-5',
        isOverview
          ? 'xl:h-[calc(100dvh-4.25rem)] xl:grid-cols-[minmax(0,1fr)_400px] xl:items-stretch'
          : 'xl:grid-cols-[minmax(0,1fr)_380px] xl:items-start',
      )}
    >
      <div className={clsx('min-w-0', isOverview ? 'flex flex-col' : 'space-y-4')}>
        {ward.error && <ErrorNote>{describeError(ward.error)}</ErrorNote>}

        {isOverview ? (
          <section aria-label={t('ward.bedsAria')} className="flex flex-1 flex-col">
            <header className="mb-4 flex flex-wrap items-end justify-between gap-3">
              <div>
                <p className="eyebrow text-plum-600 dark:text-marigold-300">{t('app.labourWard')}</p>
                <h1 className="font-display text-4xl leading-none text-plum-900 dark:text-paper-50">{t('ward.bedsAria')}</h1>
              </div>
              {ward.data && (
                <div className="flex flex-wrap items-center gap-2">
                  <Badge tone="neutral" icon={false}>{t('ward.occupiedCount', { occupied: occupiedCount, empty: emptyCount })}</Badge>
                  {totalAlerts > 0 && (
                    <Badge tone="alert">{totalAlerts > 1 ? t('ward.alertMany', { n: totalAlerts }) : t('ward.alertOne', { n: totalAlerts })}</Badge>
                  )}
                </div>
              )}
            </header>
            <div className="grid flex-1 grid-cols-1 gap-4 xl:auto-rows-fr sm:grid-cols-2 2xl:grid-cols-3">
              {ward.isLoading
                ? [1, 2, 3, 4, 5, 6].map((n) => <div key={n} className="min-h-40 animate-pulse rounded-[22px] bg-plum-900/5 dark:bg-white/5" />)
                : beds.map((b) => <BedCard key={b.bed} bed={b} onSelect={() => navigate(`/app/bed/${b.bed}`)} />)}
            </div>
          </section>
        ) : (
          <div className="space-y-4">
            <div className="no-print flex items-center justify-between gap-3">
              <button
                type="button"
                onClick={() => navigate('/app')}
                className="inline-flex h-10 items-center gap-2 rounded-full border border-plum-900/15 bg-white px-4 text-sm font-semibold text-plum-900 shadow-xs transition hover:border-plum-900/25 hover:bg-plum-900/[0.04] dark:border-white/15 dark:bg-plum-900 dark:text-paper-50 dark:hover:bg-white/10"
              >
                <ArrowLeft size={16} className="rtl:rotate-180" />
                {t('ward.backToBeds')}
              </button>
            </div>

            {selectedBed?.encounter ? (
              <BedDetail key={selectedBed.encounter.id} bed={selectedBed} asOf={ward.data!.asOf} />
            ) : ward.data ? (
              <div className="rounded-[22px] border border-dashed border-plum-900/15 bg-white/50 p-12 text-center text-ink-soft dark:border-white/15 dark:bg-plum-900/30 dark:text-paper-300">
                <Bed size={28} className="mx-auto mb-3 opacity-60" />
                <p className="text-base font-medium">{t('ward.bedEmptySentence', { n: selectedBedNumber })}</p>
              </div>
            ) : (
              <div className="h-64 animate-pulse rounded-[22px] bg-plum-900/5 dark:bg-white/5" />
            )}
          </div>
        )}
      </div>

      <aside
        id="voice-dock"
        className={clsx(
          'scroll-mt-16 flex flex-col gap-3.5',
          isOverview ? 'xl:h-full' : 'xl:sticky xl:top-[4.25rem] xl:self-start',
        )}
        aria-label={t('ward.voiceAndAlertsAria')}
      >
        <VoiceDock featured={isOverview} onBed={(b) => navigate(`/app/bed/${b}`)} />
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

function openAlertCount(bed: BedView): number {
  return (bed.alerts ?? []).filter((a) => a.current && a.status !== 'resolved' && a.status !== 'invalidated').length;
}

/** One bed: who, how she is, and what needs doing, in one calm card. */
function BedCard({ bed, onSelect }: { bed: BedView; onSelect: () => void }) {
  const { language } = usePrefs();
  const { t, stage, fieldShort, value: formatValue, duration } = useI18n();
  const e = bed.encounter;
  if (!e) {
    return (
      <button type="button" onClick={onSelect}
        className="flex flex-col items-center justify-center gap-1 rounded-[22px] border border-dashed border-plum-900/15 px-5 py-4 text-center text-ink-soft transition hover:bg-plum-900/[0.03] dark:border-white/15 dark:text-paper-300 dark:hover:bg-white/5">
        <span className="font-mono text-xs font-semibold uppercase tracking-wider">{t('common.bed', { n: bed.bed })}</span>
        <span className="text-sm">{t('ward.empty')}</span>
      </button>
    );
  }
  const alerts = openAlertCount(bed);
  const alertFields = new Set(
    (bed.alerts ?? []).filter((a) => a.current && a.status !== 'resolved' && a.status !== 'invalidated').map((a) => a.source.field),
  );
  const next = [...(bed.reminders ?? [])]
    .filter((r) => r.status === 'overdue' || r.status === 'due')
    .sort((a, b) => REMINDER_RANK[a.status] - REMINDER_RANK[b.status] || b.overdueMinutes - a.overdueMinutes)[0];
  return (
    <button type="button" onClick={onSelect}
      className={clsx(
        'group flex flex-col gap-4 rounded-[22px] border bg-white p-5 text-start shadow-xs transition hover:-translate-y-0.5 hover:shadow-md dark:bg-plum-900',
        alerts > 0 ? 'border-alert/40 ring-1 ring-alert/20' : 'border-plum-900/10 dark:border-white/10',
      )}>
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <p className="font-mono text-xs font-semibold uppercase tracking-wider text-plum-600 dark:text-marigold-300">{t('common.bed', { n: bed.bed })}</p>
          <p className="mt-1 truncate font-display text-[2rem] leading-none text-plum-900 dark:text-paper-50">{localizeName(e.name, language)}</p>
          <p className="mt-1.5 text-sm text-ink-soft dark:text-paper-300">{stage(e.stage)}</p>
        </div>
        {alerts > 0 ? (
          <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-alert px-2.5 py-1 text-xs font-semibold text-white">
            <AlertTriangle size={12} />
            {alerts > 1 ? t('ward.alertMany', { n: alerts }) : t('ward.alertOne', { n: alerts })}
          </span>
        ) : (
          <ArrowRight size={18} className="mt-1 shrink-0 text-plum-400 transition group-hover:translate-x-0.5 rtl:rotate-180" />
        )}
      </div>
      <dl className="grid grid-cols-3 gap-2">
        {(['fhr', 'dilation', 'bp'] as const).map((f) => {
          const o = bed.latest?.[f];
          return (
            <div key={f} className="rounded-xl bg-plum-900/[0.035] px-3 py-2 dark:bg-white/5">
              <dt className="text-[11px] font-medium uppercase tracking-wide text-ink-soft dark:text-paper-300">{fieldShort(f)}</dt>
              <dd className={clsx('mt-0.5 truncate text-lg font-semibold tabular-nums', alertFields.has(f) ? 'text-alert' : 'text-plum-900 dark:text-paper-50')}>
                {o ? (isBP(o.value) ? `${o.value.systolic}/${o.value.diastolic}` : formatValue(o.field, o.value)) : '—'}
              </dd>
            </div>
          );
        })}
      </dl>
      {next && (
        <p className={clsx('mt-auto inline-flex w-fit items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-semibold',
          next.status === 'overdue' ? 'bg-alert-soft text-alert dark:bg-alert/25 dark:text-paper-50' : 'bg-pending-soft text-pending dark:bg-marigold-400/20 dark:text-marigold-200')}>
          <Clock size={12} />
          {fieldShort(next.field)} · {next.status === 'overdue' ? t('bed.overdueBy', { duration: duration(next.overdueMinutes) }) : t('bed.dueNow')}
        </p>
      )}
    </button>
  );
}

const REMINDER_RANK: Record<Reminder['status'], number> = { overdue: 0, due: 1, initial_required: 2, upcoming: 3, deferred: 4 };

function NotificationsPanel() {
  const notes = useNotifications();
  const { language } = usePrefs();
  const { t } = useI18n();
  const alerts = notes.data?.alerts ?? [];
  if (alerts.length === 0) return null;
  return (
    <section aria-label={t('ward.spokenAlertsAria')} className="rounded-2xl border border-alert/25 bg-white p-4 dark:border-alert/30 dark:bg-plum-900">
      <div className="mb-2.5 flex items-center justify-between">
        <h2 className="text-sm font-semibold uppercase tracking-wide text-alert">{t('ward.alertsToSpeak')}</h2>
        <span className="rounded-full bg-alert px-2 py-0.5 font-mono text-[11px] font-bold text-white">{alerts.length}</span>
      </div>
      <ul className="space-y-2" aria-live="assertive">
        {alerts.map((a) => (
          <li key={a.alertId + a.alertVersion} className="flex gap-2.5 rounded-xl bg-alert-soft px-3 py-2.5 text-sm text-alert">
            <AlertTriangle className="mt-0.5 shrink-0" size={16} />
            <span className="min-w-0">
              <span className="block font-semibold leading-snug">{pick(a.messages, language)}</span>
              <span className="mt-1 block text-[11px]">{t('ward.dueBedMeta', { time: clock(a.dueAt), bed: a.bed })}</span>
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}
