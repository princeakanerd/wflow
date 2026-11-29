import clsx from 'clsx';
import { useEffect } from 'react';
import { useNavigate, useParams } from 'react-router';
import { AlertTriangle, ArrowLeft, ArrowRight, Bed, Mic } from '../components/icons';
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

  const occupiedCount = beds.filter((b) => b.encounter).length;
  const emptyCount = Math.max(0, beds.length - occupiedCount);
  const totalAlerts = beds.reduce(
    (sum, b) => sum + (b.alerts ?? []).filter((a) => a.current && a.status !== 'resolved' && a.status !== 'invalidated').length,
    0,
  );

  useEffect(() => {
    document.title = t('ward.docTitle');
  }, [t]);

  return (
    <div className="mx-auto grid max-w-[1600px] grid-cols-1 gap-5 p-4 sm:px-6 sm:py-5 xl:grid-cols-[minmax(0,1fr)_372px]">
      <div className="min-w-0 space-y-4">
        {ward.error && <ErrorNote>{describeError(ward.error)}</ErrorNote>}

        {selectedBedNumber === null ? (
          <section aria-label={t('ward.bedsAria')} className="space-y-4">
            <div className="relative overflow-hidden rounded-[28px] border border-plum-900/10 bg-paper-50 p-5 shadow-xs dark:border-white/10 dark:bg-plum-900/60 sm:p-6">
              {/* Subtle architectural hospital ward grid backdrop */}
              <div className="grid-paper pointer-events-none absolute inset-0 opacity-55 dark:hidden" aria-hidden="true" />
              <div className="grid-paper-dark pointer-events-none absolute inset-0 hidden opacity-45 dark:block" aria-hidden="true" />
              <div
                className="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_at_85%_10%,rgb(229_154_38/0.11),transparent_55%),radial-gradient(ellipse_at_10%_95%,rgb(127_61_102/0.09),transparent_55%)]"
                aria-hidden="true"
              />

              <div className="relative">
                <header className="mb-5 flex flex-wrap items-end justify-between gap-3">
                  <div>
                    <p className="eyebrow text-plum-600 dark:text-marigold-300">{t('app.labourWard')}</p>
                    <h1 className="font-display text-4xl leading-none text-plum-900 dark:text-paper-50 sm:text-5xl">
                      {t('ward.bedsAria')}
                    </h1>
                    <p className="mt-1.5 text-sm text-ink-soft dark:text-paper-300">{t('ward.selectBedPrompt')}</p>
                  </div>
                  {ward.data && (
                    <div className="flex flex-wrap items-center gap-2">
                      <Badge tone="neutral" icon={false} className="bg-white/90 dark:bg-plum-950/70">
                        {t('ward.occupiedCount', { occupied: occupiedCount, empty: emptyCount })}
                      </Badge>
                      {totalAlerts > 0 && (
                        <Badge tone="alert">
                          {totalAlerts > 1 ? t('ward.alertMany', { n: totalAlerts }) : t('ward.alertOne', { n: totalAlerts })}
                        </Badge>
                      )}
                    </div>
                  )}
                </header>

                <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
                  {ward.isLoading &&
                    Array.from({ length: 6 }, (_, i) => (
                      <div key={i} className="h-52 animate-pulse rounded-[22px] bg-plum-900/5 dark:bg-white/5" />
                    ))}
                  {beds.map((b) => (
                    <BedBayCard
                      key={b.bed}
                      bed={b}
                      onSelect={() => navigate(`/app/bed/${b.bed}`)}
                    />
                  ))}
                </div>
              </div>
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

      <aside id="voice-dock" className="scroll-mt-16 space-y-3 xl:sticky xl:top-[4.25rem] xl:self-start" aria-label={t('ward.voiceAndAlertsAria')}>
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

function BedBayCard({ bed, onSelect }: { bed: BedView; onSelect: () => void }) {
  const { language } = usePrefs();
  const { t } = useI18n();
  const e = bed.encounter;
  const openAlerts = (bed.alerts ?? []).filter((a) => a.current && a.status !== 'resolved' && a.status !== 'invalidated');
  const alert = openAlerts.length > 0;

  if (!e) {
    return (
      <button
        type="button"
        onClick={onSelect}
        className="group flex min-h-[206px] flex-col items-center justify-between rounded-[22px] border border-dashed border-plum-900/18 bg-white/65 p-5 text-center text-ink-soft transition hover:border-plum-900/35 hover:bg-white/90 dark:border-white/15 dark:bg-plum-950/35 dark:text-paper-300 dark:hover:bg-plum-950/60"
      >
        <span className="self-start rounded-full border border-plum-900/12 bg-paper-50 px-3 py-1 font-mono text-[11px] font-semibold uppercase tracking-wider text-ink-soft dark:border-white/15 dark:bg-plum-900 dark:text-paper-300">
          {t('common.bed', { n: bed.bed })}
        </span>
        <HospitalBedArt occupied={false} alert={false} />
        <span className="text-sm font-medium">{t('ward.empty')}</span>
      </button>
    );
  }

  return (
    <button
      type="button"
      onClick={onSelect}
      className={clsx(
        'group relative flex min-h-[206px] flex-col justify-between overflow-hidden rounded-[22px] border bg-white/95 p-5 text-start shadow-xs transition duration-200 hover:-translate-y-0.5 hover:shadow-md dark:bg-plum-950/85 dark:text-paper-50',
        alert
          ? 'border-alert/70 ring-1 ring-alert/25 hover:border-alert'
          : 'border-plum-900/10 hover:border-plum-700/40 dark:border-white/12 dark:hover:border-marigold-400/50',
      )}
    >
      {alert && <span className="absolute inset-x-0 top-0 h-1.5 bg-alert" aria-hidden="true" />}

      <div className="flex items-center justify-between gap-2">
        <span className="inline-flex items-center gap-1.5 rounded-full bg-plum-800 px-3 py-1 font-mono text-[11px] font-bold uppercase tracking-wider text-marigold-300 dark:bg-marigold-400 dark:text-plum-950">
          {t('common.bed', { n: bed.bed })}
        </span>
        {alert && (
          <span className="inline-flex items-center gap-1 rounded-full bg-alert px-2.5 py-1 text-[11px] font-semibold leading-none text-white shadow-xs">
            <AlertTriangle size={12} />
            {openAlerts.length > 1 ? t('ward.alertMany', { n: openAlerts.length }) : t('ward.alertOne', { n: openAlerts.length })}
          </span>
        )}
      </div>

      <div className="my-2 flex justify-center">
        <HospitalBedArt occupied alert={alert} />
      </div>

      <div className="flex items-end justify-between gap-2 border-t border-plum-900/8 pt-3 dark:border-white/10">
        <p className="min-w-0 truncate font-display text-3xl leading-none text-plum-900 dark:text-paper-50">
          {localizeName(e.name, language)}
        </p>
        <span className="inline-flex shrink-0 items-center gap-1 text-xs font-semibold text-plum-700 transition group-hover:translate-x-0.5 dark:text-marigold-300">
          {t('ward.openChart')}
          <ArrowRight size={14} className="rtl:rotate-180" />
        </span>
      </div>
    </button>
  );
}

/** Calm editorial hospital bed illustration for each labour-ward bay. */
function HospitalBedArt({ occupied, alert }: { occupied: boolean; alert: boolean }) {
  return (
    <svg viewBox="0 0 144 74" className="h-[66px] w-[132px]" aria-hidden="true">
      {/* Subtle floor shadow */}
      <ellipse cx="76" cy="67" rx="52" ry="4" className="fill-plum-900/[0.08] dark:fill-black/35" />

      {/* Bedside IV / monitor stand on left */}
      <line x1="18" y1="12" x2="18" y2="63" stroke="currentColor" strokeOpacity="0.25" strokeWidth="2" strokeLinecap="round" />
      <line x1="12" y1="63" x2="24" y2="63" stroke="currentColor" strokeOpacity="0.25" strokeWidth="2" strokeLinecap="round" />
      <rect
        x="11"
        y="17"
        width="14"
        height="10"
        rx="2.5"
        className={
          alert
            ? 'fill-alert/20 stroke-alert'
            : occupied
              ? 'fill-plum-100 stroke-plum-400 dark:fill-plum-800 dark:stroke-marigold-400/60'
              : 'fill-paper-100 stroke-plum-900/20 dark:fill-plum-900 dark:stroke-white/20'
        }
        strokeWidth="1.4"
      />
      {occupied && (
        <path
          d="M13.5 22h2.2l1.2-2.6 1.6 5.2 1.2-2.6h2.8"
          fill="none"
          className={alert ? 'stroke-alert' : 'stroke-plum-700 dark:stroke-marigold-300'}
          strokeWidth="1.4"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      )}

      {/* Hospital bed headboard & footboard */}
      <path
        d="M34 22v42M126 32v32"
        stroke="currentColor"
        strokeOpacity={occupied ? 0.55 : 0.25}
        strokeWidth="3"
        strokeLinecap="round"
      />
      {/* Bed wheels */}
      <circle cx="34" cy="65" r="2.5" className="fill-plum-900/40 dark:fill-paper-300/40" />
      <circle cx="126" cy="65" r="2.5" className="fill-plum-900/40 dark:fill-paper-300/40" />

      {/* Bed base frame */}
      <rect
        x="34"
        y="49"
        width="92"
        height="6"
        rx="2.5"
        className={occupied ? 'fill-plum-800/85 dark:fill-plum-700' : 'fill-plum-900/15 dark:fill-white/15'}
      />

      {/* Mattress */}
      <rect
        x="36"
        y="37"
        width="88"
        height="12"
        rx="4"
        className={
          occupied
            ? 'fill-paper-200 stroke-plum-900/20 dark:fill-plum-800 dark:stroke-white/20'
            : 'fill-white stroke-plum-900/18 dark:fill-plum-900/60 dark:stroke-white/15'
        }
        strokeWidth="1.4"
      />

      {/* Pillow */}
      <rect
        x="39"
        y="31"
        width="20"
        height="8"
        rx="4"
        className={
          occupied
            ? 'fill-white stroke-plum-900/18 dark:fill-paper-100/90 dark:stroke-plum-700'
            : 'fill-paper-100 stroke-plum-900/15 dark:fill-plum-800/80 dark:stroke-white/15'
        }
        strokeWidth="1.2"
      />

      {/* Draped blanket when occupied */}
      {occupied && (
        <>
          <path
            d="M58 37c12-4 28-4 44-1 10 2 18 3 22 4v10H58V37z"
            className={alert ? 'fill-alert/80 dark:fill-alert/75' : 'fill-plum-700 dark:fill-plum-600'}
          />
          {/* Folded sheet trim */}
          <path
            d="M58 37c5-1.6 10-2.4 16-2.6v15.6H58V37z"
            className={alert ? 'fill-alert-soft dark:fill-marigold-300/85' : 'fill-marigold-300/85 dark:fill-marigold-400/80'}
          />
        </>
      )}

      {/* Side safety rail */}
      <path
        d="M50 45h42M54 45v5M88 45v5"
        stroke="currentColor"
        strokeOpacity={occupied ? 0.3 : 0.18}
        strokeWidth="1.5"
        strokeLinecap="round"
      />
    </svg>
  );
}

function NotificationsPanel() {
  const notes = useNotifications();
  const { language } = usePrefs();
  const { t } = useI18n();
  const alerts = notes.data?.alerts ?? [];
  if (alerts.length === 0) {
    return (
      <section aria-label={t('ward.spokenAlertsAria')} className="flex items-center justify-between gap-2 rounded-2xl border border-plum-900/8 bg-white/60 px-4 py-2.5 text-xs text-ink-soft dark:border-white/10 dark:bg-plum-900/50 dark:text-paper-300">
        <span className="font-medium text-plum-900 dark:text-paper-100">{t('ward.alertsToSpeak')}</span>
        <span className="rounded-full bg-plum-900/6 px-2 py-0.5 font-mono text-[11px] font-semibold dark:bg-white/10">0</span>
      </section>
    );
  }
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
              {language !== 'en-IN' && <span className="mt-0.5 block text-xs">{a.message}</span>}
              <span className="mt-1 block text-[11px]">{t('ward.dueBedMeta', { time: clock(a.dueAt), bed: a.bed })}</span>
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}
