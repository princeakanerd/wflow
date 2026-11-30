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
            <div>

              <div className="relative">
                <header className="mb-5 flex flex-wrap items-end justify-between gap-3">
                  <div>
                    <p className="eyebrow text-plum-600 dark:text-marigold-300">{t('app.labourWard')}</p>
                    <h1 className="font-display text-4xl leading-none text-plum-950 dark:text-paper-50">
                      {t('ward.bedsAria')}
                    </h1>
                                      </div>
                  {ward.data && (
                    <div className="flex flex-wrap items-center gap-2">
                      <Badge tone="neutral" icon={false} className="bg-white dark:bg-plum-900">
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
                      <div key={i} className="h-[188px] animate-pulse rounded-2xl bg-plum-900/5 dark:bg-white/5" />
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

const REMINDER_RANK: Record<Reminder['status'], number> = { overdue: 0, due: 1, initial_required: 2, upcoming: 3, deferred: 4 };
const CARD_FIELDS = ['fhr', 'dilation', 'bp'] as const;

function BedBayCard({ bed, onSelect }: { bed: BedView; onSelect: () => void }) {
  const { language } = usePrefs();
  const { t, fieldShort, stage, value: formatValue, duration } = useI18n();
  const e = bed.encounter;
  const openAlerts = (bed.alerts ?? []).filter((a) => a.current && a.status !== 'resolved' && a.status !== 'invalidated');
  const alert = openAlerts.length > 0;
  const alertFields = new Set(openAlerts.map((a) => a.source.field));

  if (!e) {
    return (
      <button
        type="button"
        onClick={onSelect}
        className="flex min-h-[188px] flex-col justify-between rounded-2xl border-2 border-dashed border-plum-900/15 bg-transparent p-4 text-start text-ink-soft transition hover:border-plum-900/30 hover:bg-white/60 dark:border-white/15 dark:text-paper-300 dark:hover:bg-white/5"
      >
        <span className="font-mono text-xs font-bold uppercase tracking-wider">{t('common.bed', { n: bed.bed })}</span>
        <span className="flex items-center gap-2 text-base font-medium">
          <Bed size={18} className="opacity-70" /> {t('ward.empty')}
        </span>
      </button>
    );
  }

  const reminders = [...(bed.reminders ?? [])]
    .filter((r) => r.status !== 'deferred' && r.status !== 'upcoming')
    .sort((a, b) => REMINDER_RANK[a.status] - REMINDER_RANK[b.status] || b.overdueMinutes - a.overdueMinutes);
  const shown = reminders.slice(0, 2);
  const more = reminders.length - shown.length;
  const insight = bed.insights?.[0];

  return (
    <button
      type="button"
      onClick={onSelect}
      className={clsx(
        'group relative flex min-h-[188px] flex-col gap-3 overflow-hidden rounded-2xl border bg-white p-4 text-start shadow-xs transition duration-200 hover:-translate-y-0.5 hover:shadow-md dark:bg-plum-900 dark:text-paper-50',
        alert
          ? 'border-alert ring-2 ring-alert/20'
          : 'border-plum-900/12 hover:border-plum-700/50 dark:border-white/15 dark:hover:border-marigold-400/60',
      )}
    >
      {alert && <span className="absolute inset-y-0 start-0 w-1.5 bg-alert" aria-hidden="true" />}

      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <span className="font-mono text-xs font-bold uppercase tracking-wider text-plum-600 dark:text-marigold-300">
            {t('common.bed', { n: bed.bed })}
          </span>
          <p className="mt-0.5 truncate text-xl font-semibold leading-tight text-plum-950 dark:text-paper-50">
            {localizeName(e.name, language)}
          </p>
          <p className="truncate text-sm text-ink-soft dark:text-paper-300">
            {[e.age && t('bed.years', { n: e.age }), stage(e.stage)].filter(Boolean).join(' · ')}
          </p>
        </div>
        {alert ? (
          <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-alert px-2.5 py-1 text-xs font-bold text-white">
            <AlertTriangle size={13} />
            {openAlerts.length > 1 ? t('ward.alertMany', { n: openAlerts.length }) : t('ward.alertOne', { n: openAlerts.length })}
          </span>
        ) : (
          <ArrowRight size={18} className="mt-1 shrink-0 text-plum-400 transition group-hover:translate-x-0.5 group-hover:text-plum-700 rtl:rotate-180 dark:text-paper-400" />
        )}
      </div>

      <dl className="grid grid-cols-3 gap-1.5">
        {CARD_FIELDS.map((f) => {
          const o = bed.latest?.[f];
          const bad = alertFields.has(f);
          return (
            <div key={f} className={clsx('rounded-lg px-2 py-1.5', bad ? 'bg-alert-soft text-alert' : 'bg-paper-100 dark:bg-white/8')}>
              <dt className={clsx('text-[11px] font-semibold uppercase tracking-wide', bad ? 'text-alert' : 'text-ink-soft dark:text-paper-300')}>{fieldShort(f)}</dt>
              <dd className={clsx('truncate text-sm font-bold tabular-nums', bad ? 'text-alert' : 'text-plum-950 dark:text-paper-50')}>
                {o ? (isBP(o.value) ? `${o.value.systolic}/${o.value.diastolic}` : formatValue(o.field, o.value)) : '—'}
              </dd>
            </div>
          );
        })}
      </dl>

      <div className="mt-auto flex flex-wrap items-center gap-1.5 text-xs font-semibold">
        {insight && (
          <span className="inline-flex max-w-full items-center gap-1 truncate rounded-full bg-info-soft px-2 py-1 text-info dark:bg-info/25 dark:text-paper-50">
            {pick(insight.messages, language)}
          </span>
        )}
        {shown.map((r) => (
          <span
            key={r.field}
            className={clsx(
              'inline-flex items-center gap-1 rounded-full px-2 py-1',
              r.status === 'overdue' ? 'bg-alert-soft text-alert dark:bg-alert/25 dark:text-paper-50' : 'bg-pending-soft text-pending dark:bg-marigold-400/20 dark:text-marigold-200',
            )}
          >
            <Clock size={12} />
            {fieldShort(r.field)} ·{' '}
            {r.status === 'overdue' ? t('bed.overdueBy', { duration: duration(r.overdueMinutes) }) : r.status === 'due' ? t('bed.dueNow') : t('bed.neverRecorded')}
          </span>
        ))}
        {more > 0 && <span className="rounded-full bg-plum-900/6 px-2 py-1 text-ink-soft dark:bg-white/10 dark:text-paper-300">+{more}</span>}
      </div>
    </button>
  );
}

function NotificationsPanel() {
  const notes = useNotifications();
  const { language } = usePrefs();
  const { t } = useI18n();
  const alerts = notes.data?.alerts ?? [];
  // Nothing to speak: the empty panel is noise on the board.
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
              {language !== 'en-IN' && <span className="mt-0.5 block text-xs">{a.message}</span>}
              <span className="mt-1 block text-[11px]">{t('ward.dueBedMeta', { time: clock(a.dueAt), bed: a.bed })}</span>
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}
