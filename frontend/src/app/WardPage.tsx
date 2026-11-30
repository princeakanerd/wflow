import clsx from 'clsx';
import { useEffect, useState } from 'react';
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
  const [hoveredBed, setHoveredBed] = useState<number | null>(null);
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
          ? 'xl:grid-cols-[minmax(0,1fr)_408px] xl:items-stretch'
          : 'xl:grid-cols-[minmax(0,1fr)_380px] xl:items-start',
      )}
    >
      <div className={clsx('min-w-0', isOverview ? 'flex flex-col' : 'space-y-4')}>
        {ward.error && <ErrorNote>{describeError(ward.error)}</ErrorNote>}

        {isOverview ? (
          <section aria-label={t('ward.bedsAria')} className="flex flex-1 flex-col">
            <div className="relative flex flex-1 flex-col overflow-hidden rounded-[28px] border border-plum-900/10 bg-paper-50 p-5 shadow-xs dark:border-white/10 dark:bg-plum-900/60 sm:p-6">
              {/* Subtle warm architectural backdrop */}
              <div className="grid-paper pointer-events-none absolute inset-0 opacity-45 dark:hidden" aria-hidden="true" />
              <div className="grid-paper-dark pointer-events-none absolute inset-0 hidden opacity-40 dark:block" aria-hidden="true" />
              <div
                className="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_at_80%_10%,rgb(229_154_38/0.1),transparent_55%),radial-gradient(ellipse_at_12%_90%,rgb(127_61_102/0.08),transparent_55%)]"
                aria-hidden="true"
              />

              <div className="relative flex flex-1 flex-col">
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
                      <Badge tone="neutral" icon={false} className="bg-white/90 dark:bg-plum-950/75">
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

                {ward.isLoading ? (
                  <div className="grid flex-1 grid-cols-1 gap-5 lg:grid-cols-[minmax(0,1.08fr)_minmax(0,1fr)]">
                    <div className="min-h-[360px] animate-pulse rounded-[22px] bg-plum-900/5 dark:bg-white/5" />
                    <div className="min-h-[360px] animate-pulse rounded-[22px] bg-plum-900/5 dark:bg-white/5" />
                  </div>
                ) : (
                  <div className="grid flex-1 grid-cols-1 gap-5 lg:grid-cols-[minmax(0,1.08fr)_minmax(0,1fr)] lg:items-stretch">
                    {/* Single cohesive architectural Labour Ward floorplan (zero repetitive cards) */}
                    <WardFloorPlan
                      beds={beds}
                      hoveredBed={hoveredBed}
                      onHover={setHoveredBed}
                      onSelect={(n) => navigate(`/app/bed/${n}`)}
                    />

                    {/* Clean editorial bed directory paired with the floorplan */}
                    <div className="flex flex-col overflow-hidden rounded-[22px] border border-plum-900/10 bg-white/95 shadow-xs dark:border-white/12 dark:bg-plum-950/80">
                      <div className="flex flex-1 flex-col divide-y divide-plum-900/8 dark:divide-white/10">
                        {beds.map((b) => (
                          <BedDirectoryRow
                            key={b.bed}
                            bed={b}
                            highlighted={hoveredBed === b.bed}
                            onHover={setHoveredBed}
                            onSelect={() => navigate(`/app/bed/${b.bed}`)}
                          />
                        ))}
                      </div>
                    </div>
                  </div>
                )}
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
 * Single cohesive architectural Labour Ward floor plan.
 * Shows two wings of bays around a central nursing station — clicking any bay
 * opens that bed's chart, and hovering syncs with the bed directory beside it.
 */
function WardFloorPlan({
  beds,
  hoveredBed,
  onHover,
  onSelect,
}: {
  beds: BedView[];
  hoveredBed: number | null;
  onHover: (n: number | null) => void;
  onSelect: (n: number) => void;
}) {
  const { language } = usePrefs();
  const { t } = useI18n();
  const north = beds.slice(0, 3);
  const south = beds.slice(3, 6);

  return (
    <div
      aria-hidden="true"
      className="relative flex min-h-[350px] flex-col justify-between overflow-hidden rounded-[22px] border border-plum-900/12 bg-gradient-to-br from-paper-100/95 via-paper-50 to-plum-50/60 p-4 dark:border-white/12 dark:from-plum-950/95 dark:via-plum-900/80 dark:to-plum-950/90 sm:p-5"
    >
      {/* Daylight window strip along top architectural wall */}
      <div className="pointer-events-none absolute inset-x-10 top-0 h-1.5 rounded-b-full bg-marigold-300/65 dark:bg-marigold-400/35" />

      {/* Architectural room header */}
      <div className="mb-3 flex items-center justify-between text-[10px] font-mono uppercase tracking-[0.22em] text-plum-600/80 dark:text-paper-300/75">
        <span>{t('app.labourWard')}</span>
        <span className="inline-flex items-center gap-3">
          <span className="inline-flex items-center gap-1.5">
            <span className="size-2 rounded-full bg-plum-700 dark:bg-marigold-400" />
            {beds.filter((b) => b.encounter).length}
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="size-2 rounded-full border border-plum-900/35 dark:border-white/35" />
            {beds.filter((b) => !b.encounter).length}
          </span>
        </span>
      </div>

      {/* North wing bays (1, 2, 3) */}
      <div className="grid grid-cols-3 gap-2.5">
        {north.map((b) => (
          <FloorPlanBay
            key={b.bed}
            bed={b}
            name={b.encounter ? localizeName(b.encounter.name, language) : undefined}
            alert={openAlertCount(b) > 0}
            highlighted={hoveredBed === b.bed}
            side="north"
            onHover={onHover}
            onSelect={onSelect}
          />
        ))}
      </div>

      {/* Central corridor & curved Nursing Station centerpiece */}
      <div className="relative my-3 flex items-center justify-center py-2">
        <div className="absolute inset-x-0 top-1/2 h-px -translate-y-1/2 border-t border-dashed border-plum-900/15 dark:border-white/15" />
        <div className="relative flex items-center gap-2.5 rounded-full border border-plum-900/12 bg-white/95 px-4 py-1.5 shadow-xs dark:border-white/15 dark:bg-plum-950/90">
          <svg viewBox="0 0 28 14" className="h-3.5 w-7 text-plum-700 dark:text-marigold-300" fill="none">
            <path
              d="M1 7h6.5l2.2-5 3.1 10 2.6-6.5L17.4 7H27"
              stroke="currentColor"
              strokeWidth="1.7"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          </svg>
          <span className="font-mono text-[10px] font-semibold uppercase tracking-[0.2em] text-plum-800 dark:text-paper-200">
            {t('app.nav.ward')}
          </span>
        </div>
      </div>

      {/* South wing bays (4, 5, 6) */}
      <div className="grid grid-cols-3 gap-2.5">
        {south.map((b) => (
          <FloorPlanBay
            key={b.bed}
            bed={b}
            name={b.encounter ? localizeName(b.encounter.name, language) : undefined}
            alert={openAlertCount(b) > 0}
            highlighted={hoveredBed === b.bed}
            side="south"
            onHover={onHover}
            onSelect={onSelect}
          />
        ))}
      </div>
    </div>
  );
}

/** Architectural overhead bay alcove inside the ward floor plan. */
function FloorPlanBay({
  bed,
  name,
  alert,
  highlighted,
  side,
  onHover,
  onSelect,
}: {
  bed: BedView;
  name?: string;
  alert: boolean;
  highlighted: boolean;
  side: 'north' | 'south';
  onHover: (n: number | null) => void;
  onSelect: (n: number) => void;
}) {
  const occupied = !!bed.encounter;
  const num = String(bed.bed).padStart(2, '0');

  return (
    <div
      onMouseEnter={() => onHover(bed.bed)}
      onMouseLeave={() => onHover(null)}
      onClick={() => onSelect(bed.bed)}
      className={clsx(
        'group relative flex min-h-[112px] cursor-pointer flex-col justify-between rounded-2xl border p-3 transition duration-200',
        side === 'north' ? 'rounded-b-xl' : 'rounded-t-xl',
        alert
          ? highlighted
            ? 'border-alert bg-alert/15 shadow-sm ring-2 ring-alert/35'
            : 'border-alert/70 bg-alert-soft/80 dark:bg-alert/15'
          : occupied
            ? highlighted
              ? 'border-plum-700 bg-plum-900 text-paper-50 shadow-md ring-2 ring-marigold-400/50 dark:border-marigold-400 dark:bg-plum-800'
              : 'border-plum-900/14 bg-white/90 text-plum-900 shadow-xs hover:border-plum-700/50 dark:border-white/12 dark:bg-plum-900/80 dark:text-paper-50'
            : highlighted
              ? 'border-plum-900/35 bg-white/80 dark:border-white/30 dark:bg-plum-900/50'
              : 'border-dashed border-plum-900/18 bg-paper-50/50 text-ink-soft dark:border-white/15 dark:bg-plum-950/35 dark:text-paper-300',
      )}
    >
      {/* Top row: architectural bay number + minimal status beacon */}
      <div className="flex items-center justify-between gap-1">
        <span
          className={clsx(
            'font-mono text-[11px] font-bold tracking-wider',
            alert
              ? 'text-alert'
              : occupied && highlighted
                ? 'text-marigold-300'
                : occupied
                  ? 'text-plum-700 dark:text-marigold-300'
                  : 'text-ink-soft/75 dark:text-paper-400',
          )}
        >
          {num}
        </span>
        {alert ? (
          <span className="relative flex size-2.5">
            <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-alert opacity-75" />
            <span className="relative inline-flex size-2.5 rounded-full bg-alert" />
          </span>
        ) : occupied ? (
          <span
            className={clsx(
              'size-2 rounded-full',
              highlighted ? 'bg-marigold-400' : 'bg-plum-700/75 dark:bg-marigold-400/85',
            )}
          />
        ) : null}
      </div>

      {/* Minimalist architectural plan-view cot line (overhead, non-cartoonish) */}
      <div className="my-1.5 flex items-center justify-center">
        <div
          className={clsx(
            'relative h-8 w-12 rounded-md border transition',
            alert
              ? 'border-alert/55 bg-alert/15'
              : occupied && highlighted
                ? 'border-marigold-300/60 bg-white/12'
                : occupied
                  ? 'border-plum-900/18 bg-plum-100/65 dark:border-white/18 dark:bg-plum-800/75'
                  : 'border-dashed border-plum-900/18 bg-transparent dark:border-white/15',
          )}
        >
          {/* Head-end pillow bar in overhead plan view */}
          <span
            className={clsx(
              'absolute left-1.5 top-1.5 bottom-1.5 w-2 rounded-xs',
              alert
                ? 'bg-alert/55'
                : occupied && highlighted
                  ? 'bg-marigold-300'
                  : occupied
                    ? 'bg-plum-700/50 dark:bg-marigold-300/70'
                    : 'bg-plum-900/12 dark:bg-white/12',
            )}
          />
        </div>
      </div>

      {/* Subtle patient name or empty dash */}
      <p
        className={clsx(
          'truncate text-center font-display text-base leading-tight sm:text-lg',
          alert
            ? 'text-alert'
            : occupied && highlighted
              ? 'text-paper-50'
              : occupied
                ? 'text-plum-900 dark:text-paper-50'
                : 'text-xs font-sans text-ink-soft/75 dark:text-paper-400',
        )}
      >
        {name ?? '—'}
      </p>
    </div>
  );
}

/** Clean, non-repetitive editorial row for choosing a bed. */
function BedDirectoryRow({
  bed,
  highlighted,
  onHover,
  onSelect,
}: {
  bed: BedView;
  highlighted: boolean;
  onHover: (n: number | null) => void;
  onSelect: () => void;
}) {
  const { language } = usePrefs();
  const { t } = useI18n();
  const e = bed.encounter;
  const openAlerts = openAlertCount(bed);
  const alert = openAlerts > 0;

  if (!e) {
    return (
      <button
        type="button"
        onMouseEnter={() => onHover(bed.bed)}
        onMouseLeave={() => onHover(null)}
        onFocus={() => onHover(bed.bed)}
        onBlur={() => onHover(null)}
        onClick={onSelect}
        className={clsx(
          'flex flex-1 items-center justify-between gap-3 px-4 py-3 text-start transition',
          highlighted ? 'bg-plum-900/[0.04] dark:bg-white/[0.06]' : 'hover:bg-plum-900/[0.03] dark:hover:bg-white/[0.04]',
        )}
      >
        <div className="flex min-w-0 items-center gap-3">
          <span className="inline-flex min-w-[60px] justify-center rounded-full border border-plum-900/12 bg-paper-100 px-2.5 py-1 font-mono text-[11px] font-semibold uppercase tracking-wider text-ink-soft dark:border-white/15 dark:bg-plum-900 dark:text-paper-300">
            {t('common.bed', { n: bed.bed })}
          </span>
          <span className="text-sm font-medium text-ink-soft dark:text-paper-300">{t('ward.empty')}</span>
        </div>
      </button>
    );
  }

  return (
    <button
      type="button"
      onMouseEnter={() => onHover(bed.bed)}
      onMouseLeave={() => onHover(null)}
      onFocus={() => onHover(bed.bed)}
      onBlur={() => onHover(null)}
      onClick={onSelect}
      className={clsx(
        'group relative flex flex-1 items-center justify-between gap-3 px-4 py-3.5 text-start transition',
        alert
          ? highlighted
            ? 'bg-alert-soft dark:bg-alert/20'
            : 'bg-alert-soft/55 hover:bg-alert-soft/85 dark:bg-alert/12 dark:hover:bg-alert/20'
          : highlighted
            ? 'bg-plum-50 dark:bg-white/[0.08]'
            : 'hover:bg-plum-50/70 dark:hover:bg-white/[0.05]',
      )}
    >
      {alert && <span className="absolute inset-y-0 start-0 w-1 bg-alert" aria-hidden="true" />}

      <div className="flex min-w-0 items-center gap-3">
        <span
          className={clsx(
            'inline-flex min-w-[60px] shrink-0 justify-center rounded-full px-2.5 py-1 font-mono text-[11px] font-bold uppercase tracking-wider',
            alert
              ? 'bg-alert text-white'
              : 'bg-plum-800 text-marigold-300 dark:bg-marigold-400 dark:text-plum-950',
          )}
        >
          {t('common.bed', { n: bed.bed })}
        </span>
        {alert && (
          <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-alert px-2 py-0.5 text-[11px] font-semibold leading-none text-white">
            <AlertTriangle size={11} />
            {openAlerts > 1 ? t('ward.alertMany', { n: openAlerts }) : t('ward.alertOne', { n: openAlerts })}
          </span>
        )}
        <span className="flex min-w-0 flex-col gap-1">
          <span className="min-w-0 truncate font-display text-[1.65rem] leading-none text-plum-900 dark:text-paper-50">
            {localizeName(e.name, language)}
          </span>
          <BedGlance bed={bed} />
        </span>
      </div>

      <span className="inline-flex shrink-0 items-center gap-1 text-xs font-semibold text-plum-700 transition group-hover:translate-x-0.5 dark:text-marigold-300">
        <span className="hidden sm:inline">{t('ward.openChart')}</span>
        <ArrowRight size={14} className="rtl:rotate-180" />
      </span>
    </button>
  );
}

const REMINDER_RANK: Record<Reminder['status'], number> = { overdue: 0, due: 1, initial_required: 2, upcoming: 3, deferred: 4 };

/** The latest FHR, cervix and BP, and the most pressing check, on one line. */
function BedGlance({ bed }: { bed: BedView }) {
  const { t, fieldShort, value: formatValue, duration } = useI18n();
  const alertFields = new Set(
    (bed.alerts ?? []).filter((a) => a.current && a.status !== 'resolved' && a.status !== 'invalidated').map((a) => a.source.field),
  );
  const next = [...(bed.reminders ?? [])]
    .filter((r) => r.status === 'overdue' || r.status === 'due')
    .sort((a, b) => REMINDER_RANK[a.status] - REMINDER_RANK[b.status] || b.overdueMinutes - a.overdueMinutes)[0];
  return (
    <span className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs">
      {(['fhr', 'dilation', 'bp'] as const).map((f) => {
        const o = bed.latest?.[f];
        if (!o) return null;
        return (
          <span key={f} className={clsx('tabular-nums', alertFields.has(f) ? 'font-bold text-alert' : 'text-ink-soft dark:text-paper-300')}>
            <span className="font-semibold">{fieldShort(f)}</span>{' '}
            {isBP(o.value) ? `${o.value.systolic}/${o.value.diastolic}` : formatValue(o.field, o.value)}
          </span>
        );
      })}
      {next && (
        <span className={clsx('inline-flex items-center gap-1 whitespace-nowrap rounded-full px-2 py-0.5 font-semibold', next.status === 'overdue' ? 'bg-alert-soft text-alert dark:bg-alert/25 dark:text-paper-50' : 'bg-pending-soft text-pending dark:bg-marigold-400/20 dark:text-marigold-200')}>
          <Clock size={11} />
          {fieldShort(next.field)} · {next.status === 'overdue' ? t('bed.overdueBy', { duration: duration(next.overdueMinutes) }) : t('bed.dueNow')}
        </span>
      )}
    </span>
  );
}

function NotificationsPanel() {
  const notes = useNotifications();
  const { language } = usePrefs();
  const { t } = useI18n();
  const alerts = notes.data?.alerts ?? [];
  if (alerts.length === 0) {
    return (
      <section aria-label={t('ward.spokenAlertsAria')} className="flex items-center justify-between gap-2 rounded-2xl border border-plum-900/10 bg-white/80 px-4 py-3 text-xs text-ink-soft dark:border-white/10 dark:bg-plum-900/50 dark:text-paper-300">
        <span className="font-semibold text-plum-900 dark:text-paper-100">{t('ward.alertsToSpeak')}</span>
        <span className="rounded-full bg-plum-900/8 px-2.5 py-0.5 font-mono text-[11px] font-semibold text-plum-900 dark:bg-white/10 dark:text-paper-100">0</span>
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
              <span className="mt-1 block text-[11px]">{t('ward.dueBedMeta', { time: clock(a.dueAt), bed: a.bed })}</span>
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}
