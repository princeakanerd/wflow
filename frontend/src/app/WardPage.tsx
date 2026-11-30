import clsx from 'clsx';
import { useEffect } from 'react';
import { useNavigate, useParams } from 'react-router';
import { AlertTriangle, ArrowLeft, ArrowRight, Bed, Mic } from '../components/icons';
import { Portrait, patientStyle } from '../components/Portrait';
import { Badge, ErrorNote } from '../components/ui';
import { useI18n } from '../i18n';
import { clock, localizeName, pick } from '../lib/format';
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
            <div className="grid flex-1 grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:auto-rows-fr">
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

/**
 * One bed as a portrait tile: who she is and, only when it matters, an
 * emergency. Her readings and checks are one tap away on the bed page.
 */
function BedCard({ bed, onSelect }: { bed: BedView; onSelect: () => void }) {
  const { language } = usePrefs();
  const { t, stage } = useI18n();
  const e = bed.encounter;
  if (!e) {
    return (
      <button type="button" onClick={onSelect}
        className="group relative flex flex-col items-center justify-center gap-2 overflow-hidden rounded-[26px] border border-dashed border-plum-900/20 text-center text-ink-soft transition hover:border-plum-900/35 hover:bg-white/60 dark:border-white/15 dark:text-paper-300 dark:hover:bg-white/5">
        <EmptyBedArt className="h-14 w-24 text-plum-300 transition group-hover:text-plum-500 dark:text-plum-500" />
        <span className="font-mono text-xs font-semibold uppercase tracking-[0.2em]">{t('common.bed', { n: bed.bed })}</span>
        <span className="text-sm">{t('ward.empty')}</span>
      </button>
    );
  }
  const alerts = openAlertCount(bed);
  const urgent = alerts > 0;
  const name = localizeName(e.name, language);
  return (
    <button type="button" onClick={onSelect}
      className={clsx(
        'group relative isolate flex min-h-[200px] overflow-hidden rounded-[26px] bg-plum-950 text-start text-paper-50 shadow-[0_24px_50px_-30px_rgb(23_7_18/0.8)] transition duration-300 hover:-translate-y-1 hover:shadow-[0_30px_60px_-28px_rgb(23_7_18/0.9)]',
        urgent && 'ring-2 ring-alert ring-offset-2 ring-offset-paper-50 dark:ring-offset-plum-950',
      )}>
      <span aria-hidden="true" className={clsx('absolute inset-0 -z-10 transition duration-500 group-hover:opacity-100',
        urgent ? 'bg-[radial-gradient(ellipse_at_70%_100%,rgb(192_38_45/0.45),transparent_65%)] opacity-90'
          : 'bg-[radial-gradient(ellipse_at_70%_100%,rgb(201_167_232/0.28),transparent_65%)] opacity-70')} />
      <span aria-hidden="true" className="grid-paper-dark absolute inset-0 -z-10 opacity-30" />

      <span className="relative z-10 flex flex-1 flex-col justify-between p-5">
        <span className="flex items-center gap-2">
          <span className="font-mono text-xs font-semibold uppercase tracking-[0.2em] text-marigold-300">{t('common.bed', { n: bed.bed })}</span>
          {urgent && (
            <span className="inline-flex items-center gap-1.5 rounded-full bg-alert px-2.5 py-1 text-xs font-semibold text-white">
              <span className="relative flex size-2"><span className="absolute inline-flex size-full animate-ping rounded-full bg-white/80" /><span className="relative inline-flex size-2 rounded-full bg-white" /></span>
              {alerts > 1 ? t('ward.alertMany', { n: alerts }) : t('ward.alertOne', { n: alerts })}
            </span>
          )}
        </span>
        <span>
          <span className="block max-w-[60%] font-display text-[2.4rem] leading-none [text-shadow:0_2px_12px_rgb(0_0_0/0.6)]">{name}</span>
          <span className="mt-1 block text-sm text-paper-300">{stage(e.stage)}</span>
          <span className="mt-3 inline-flex items-center gap-1.5 text-sm font-semibold text-marigold-300 opacity-0 transition duration-300 group-hover:translate-x-1 group-hover:opacity-100 group-focus-visible:opacity-100">
            {t('ward.openChart')} <ArrowRight size={15} className="rtl:rotate-180" />
          </span>
        </span>
      </span>
      <Portrait s={patientStyle(e.name)}
        className="pointer-events-none absolute -bottom-1 -end-3 h-[80%] max-h-52 w-auto origin-bottom transition duration-500 group-hover:scale-[1.04]" />
    </button>
  );
}

function EmptyBedArt({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 96 56" className={className} fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
      <path d="M6 44V12M90 44V30M6 30h84" />
      <rect x="12" y="20" width="20" height="10" rx="4" />
      <path d="M36 30V24c0-2 2-4 4-4h42c4 0 8 4 8 8v2" />
    </svg>
  );
}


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
