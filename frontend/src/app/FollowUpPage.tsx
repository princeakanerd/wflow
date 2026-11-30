import clsx from 'clsx';
import { useEffect, useRef, useState } from 'react';
import { AlertTriangle, ArrowLeft, ArrowRight, Check, Clock, Phone, Users } from '../components/icons';
import { Badge, Button, Empty, ErrorNote } from '../components/ui';
import { useI18n, type I18nKey } from '../i18n';
import { clock, day, isRTL, LOCALES, maskPhone } from '../lib/format';
import { useClock, useFollowUpLanguage, useFollowUpReply, useFollowUps, useFollowUpTranslation, useStopFollowUp, useTaskEvent } from '../lib/queries';
import type { CheckIn, CommunityTask, FollowUp, FollowUpMessage, Locale } from '../lib/types';
import { speak } from '../lib/voice';

type TopView = 'mothers' | 'tasks';
type TaskFilter = 'new' | 'ack' | 'done';

export function FollowUpPage() {
  const { t, describeError } = useI18n();
  const list = useFollowUps();
  const clockMutation = useClock();
  const stop = useStopFollowUp();
  const [view, setView] = useState<TopView>('mothers');
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const followUps = list.data?.followUps ?? [];
  const tasks = list.data?.tasks ?? [];
  const openTasks = tasks.filter((item) => item.status !== 'closed');
  const hasUrgentTask = openTasks.some((item) => item.priority === 'urgent' && item.status === 'open');
  const current = selectedId ? followUps.find((f) => f.id === selectedId) : undefined;

  useEffect(() => {
    document.title = t('followup.docTitle');
  }, [t]);

  return (
    <div className="mx-auto max-w-[1440px] space-y-5 p-4 sm:px-6 sm:py-5">
      {/* Warm editorial hero banner */}
      <div className="relative overflow-hidden rounded-[28px] bg-plum-900 p-6 text-paper-50 shadow-[0_24px_60px_-36px_rgb(23_7_18/0.75)] sm:px-8 sm:py-7">
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_at_85%_15%,rgb(242_184_79/0.22),transparent_55%),radial-gradient(ellipse_at_10%_100%,rgb(165_98_138/0.28),transparent_55%)]"
        />
        <HomeCareArt />

        <div className="relative flex flex-col gap-5 lg:flex-row lg:items-end lg:justify-between">
          <div>
            <p className="eyebrow text-marigold-300">{t('followup.eyebrow')}</p>
            <h1 className="mt-1 font-display text-4xl leading-none text-paper-50 sm:text-5xl">
              {t('followup.heading')}
            </h1>
            <p className="mt-2 max-w-xl text-sm text-paper-200">{t('followup.subtitleSimple')}</p>
          </div>

          <div className="flex flex-wrap items-center gap-2.5">
            {followUps.length > 0 && (
              <div
                role="tablist"
                aria-label={t('followup.heading')}
                className="inline-flex rounded-full border border-white/15 bg-plum-950/65 p-1 backdrop-blur"
              >
                <button
                  type="button"
                  role="tab"
                  aria-selected={view === 'mothers'}
                  onClick={() => setView('mothers')}
                  className={clsx(
                    'inline-flex items-center gap-2 rounded-full px-4 py-1.5 text-xs font-semibold transition',
                    view === 'mothers' ? 'bg-marigold-400 text-plum-950 shadow-xs' : 'text-paper-200 hover:text-white',
                  )}
                >
                  {t('followup.mothersAria')}
                  <span
                    className={clsx(
                      'rounded-full px-1.5 py-0.5 font-mono text-[10px]',
                      view === 'mothers' ? 'bg-plum-950/15 text-plum-950' : 'bg-white/12 text-paper-100',
                    )}
                  >
                    {followUps.length}
                  </span>
                </button>
                <button
                  type="button"
                  role="tab"
                  aria-selected={view === 'tasks'}
                  onClick={() => setView('tasks')}
                  className={clsx(
                    'inline-flex items-center gap-2 rounded-full px-4 py-1.5 text-xs font-semibold transition',
                    view === 'tasks' ? 'bg-marigold-400 text-plum-950 shadow-xs' : 'text-paper-200 hover:text-white',
                  )}
                >
                  {hasUrgentTask && <span className="size-2 rounded-full bg-alert ring-2 ring-white/80" aria-hidden="true" />}
                  {t('followup.ashaTasks')}
                  <span
                    className={clsx(
                      'rounded-full px-1.5 py-0.5 font-mono text-[10px]',
                      view === 'tasks' ? 'bg-plum-950/15 text-plum-950' : 'bg-white/12 text-paper-100',
                    )}
                  >
                    {openTasks.length}
                  </span>
                </button>
              </div>
            )}

            <button
              type="button"
              onClick={() => clockMutation.mutate({ advance: 1440 })}
              disabled={clockMutation.isPending}
              className="inline-flex h-9 items-center gap-1.5 rounded-full border border-white/18 bg-white/10 px-3.5 text-xs font-semibold text-paper-50 transition hover:bg-white/18 disabled:opacity-50"
            >
              <Clock size={14} />
              {t('followup.advanceDay')}
            </button>
          </div>
        </div>
      </div>

      {list.error && <ErrorNote>{describeError(list.error)}</ErrorNote>}

      {followUps.length === 0 ? (
        <Empty>{t('followup.empty')}</Empty>
      ) : view === 'tasks' ? (
        <TaskBoard tasks={tasks} followUps={followUps} />
      ) : !current ? (
        <section aria-label={t('followup.mothersAria')} className="grid grid-cols-1 gap-4 md:grid-cols-2">
          {followUps.map((f) => (
            <MotherJourneyCard key={f.id} followUp={f} onOpen={() => setSelectedId(f.id)} />
          ))}
        </section>
      ) : (
        <FocusedMotherView
          followUp={current}
          tasks={tasks.filter((item) => item.followUpId === current.id)}
          allFollowUps={followUps}
          onBack={() => setSelectedId(null)}
          onStop={(reason) => stop.mutate({ followUpId: current.id, reason })}
          onOpenAllTasks={() => setView('tasks')}
        />
      )}
    </div>
  );
}

/** Collects plain-language explanations for why a mother needs attention. */
function useAttentionReasons(followUp: FollowUp): { urgent: boolean; lines: string[] } {
  const { t, checkIn, dangerSign } = useI18n();
  const lines: string[] = [];
  let urgent = false;

  for (const c of followUp.checkIns) {
    const label = checkIn(c.label);
    if (c.outcome === 'danger' || c.dangerSigns.length > 0) {
      urgent = true;
      const signs = c.dangerSigns.map((d) => dangerSign(d)).join('; ');
      lines.push(t('followup.whyDangerLine', { label, signs: signs || t('followup.stateDanger') }));
    } else if (c.outcome === 'unreachable' || c.status === 'no_response') {
      lines.push(t('followup.whyUnreachableLine', { label }));
    } else if (c.outcome === 'unclear') {
      lines.push(t('followup.whyUnclearLine', { label }));
    }
  }
  return { urgent, lines };
}

/** Warm decorative SVG in the hero card: sunlit arched window + maternal heartbeat arc. */
function HomeCareArt() {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 220 140"
      className="pointer-events-none absolute -top-2 end-6 hidden h-36 w-56 opacity-35 lg:block"
      fill="none"
    >
      <path d="M126 136V58a42 42 0 0 1 84 0v78" stroke="#f7cf7f" strokeOpacity="0.45" strokeWidth="1.5" />
      <circle cx="168" cy="52" r="16" fill="#f2b84f" fillOpacity="0.28" />
      <path
        d="M12 96c26 0 38-28 58-28 15 0 22 18 34 18h14l7-16 10 32 8-20 6 8h58"
        stroke="#f7cf7f"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

/** Self-explanatory 4-step post-discharge check-in timeline with plain status labels. */
function CheckInTimeline({ checkIns, compact = false }: { checkIns: CheckIn[]; compact?: boolean }) {
  const { t, checkIn } = useI18n();

  return (
    <div className={clsx('rounded-2xl bg-paper-100/90 dark:bg-plum-950/65', compact ? 'px-4 py-3.5' : 'px-4 py-4')}>
      <p className="mb-3 text-[11px] font-mono font-semibold uppercase tracking-[0.16em] text-ink-soft dark:text-paper-300">
        {t('followup.scheduleTitle')}
      </p>
      <div className="relative grid grid-cols-2 gap-3 sm:grid-cols-4 sm:gap-2">
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-x-8 top-3.5 hidden h-0.5 bg-plum-900/12 dark:bg-white/12 sm:block"
        />
        {checkIns.map((c) => {
          const danger = c.outcome === 'danger' || c.dangerSigns.length > 0;
          const safe = c.outcome === 'safe';
          const noReply = c.outcome === 'unreachable' || c.status === 'no_response' || c.outcome === 'unclear';
          const active = c.status === 'in_progress';

          const statusText = danger
            ? t('followup.stateDanger')
            : safe
              ? t('followup.stateSafe')
              : active
                ? t('followup.stateWaiting')
                : noReply
                  ? t('followup.stateNoReply')
                  : t('followup.stateUpcoming');

          return (
            <div key={c.id} className="relative flex flex-col items-start sm:items-center sm:text-center">
              <span
                className={clsx(
                  'grid size-7 place-items-center rounded-full border-2 text-xs font-bold transition',
                  danger
                    ? 'border-alert bg-alert text-white shadow-xs'
                    : safe
                      ? 'border-ok bg-ok text-white'
                      : active
                        ? 'border-marigold-500 bg-marigold-400 text-plum-950 ring-4 ring-marigold-400/25'
                        : noReply
                          ? 'border-pending bg-pending-soft text-pending'
                          : 'border-plum-900/20 bg-white text-ink-soft dark:border-white/20 dark:bg-plum-900 dark:text-paper-300',
                )}
              >
                {danger ? '!' : safe ? <Check size={13} /> : noReply ? '!' : <span className="size-1.5 rounded-full bg-current" />}
              </span>
              <span className="mt-2 text-xs font-semibold leading-tight text-plum-900 dark:text-paper-50">
                {t('followup.afterBirth', { label: checkIn(c.label) })}
              </span>
              <span
                className={clsx(
                  'mt-0.5 text-[11px] font-medium leading-tight',
                  danger
                    ? 'font-semibold text-alert'
                    : safe
                      ? 'text-ok'
                      : active
                        ? 'text-marigold-700 dark:text-marigold-300'
                        : noReply
                          ? 'text-pending'
                          : 'text-ink-soft dark:text-paper-400',
                )}
              >
                {statusText}
              </span>
            </div>
          );
        })}
      </div>
    </div>
  );
}

/** Aesthetic overview card for a mother's 6-week recovery journey. */
function MotherJourneyCard({ followUp, onOpen }: { followUp: FollowUp; onOpen: () => void }) {
  const { t, followUpStatus } = useI18n();
  const { urgent, lines } = useAttentionReasons(followUp);
  const needsAttention = lines.length > 0;
  const initial = followUp.motherName.trim().charAt(0).toUpperCase() || 'M';

  return (
    <button
      type="button"
      onClick={onOpen}
      className={clsx(
        'group relative flex flex-col justify-between overflow-hidden rounded-[26px] border bg-white p-6 text-start shadow-xs transition duration-200 hover:-translate-y-0.5 hover:shadow-md dark:bg-plum-900/80',
        urgent
          ? 'border-alert/45 ring-1 ring-alert/15 hover:border-alert'
          : 'border-plum-900/10 hover:border-plum-700/40 dark:border-white/12 dark:hover:border-marigold-400/50',
      )}
    >
      {urgent && <span className="absolute inset-x-0 top-0 h-1.5 bg-alert" aria-hidden="true" />}

      <div className="flex items-center justify-between gap-3">
        <div className="flex min-w-0 items-center gap-3.5">
          <span
            aria-hidden="true"
            className={clsx(
              'grid size-12 shrink-0 place-items-center rounded-2xl font-display text-2xl',
              urgent
                ? 'bg-alert-soft text-alert dark:bg-alert/20 dark:text-paper-50'
                : 'bg-plum-800 text-marigold-300 dark:bg-marigold-400 dark:text-plum-950',
            )}
          >
            {initial}
          </span>
          <div className="min-w-0">
            <h2 className="truncate font-display text-3xl leading-none text-plum-900 dark:text-paper-50">
              {followUp.motherName}
            </h2>
            <p className="mt-1 text-xs text-ink-soft dark:text-paper-300">
              {LOCALES.find((l) => l.locale === followUp.language)?.native ?? followUp.language}
            </p>
          </div>
        </div>

        {followUp.status !== 'active' ? (
          <Badge tone="neutral" icon={false}>{followUpStatus(followUp.status)}</Badge>
        ) : needsAttention ? (
          <Badge tone={urgent ? 'alert' : 'pending'}>{t('followup.alertReported')}</Badge>
        ) : (
          <Badge tone="ok">{t('followup.onTrack')}</Badge>
        )}
      </div>

      {/* Clear 1-line preview of WHY she needs attention right on the card */}
      {lines[0] && (
        <div
          className={clsx(
            'mt-4 flex items-start gap-2 rounded-xl px-3.5 py-2.5 text-xs font-medium',
            urgent ? 'bg-alert-soft/85 text-alert dark:bg-alert/20 dark:text-paper-50' : 'bg-pending-soft text-pending',
          )}
        >
          <AlertTriangle size={14} className="mt-0.5 shrink-0" />
          <span className="line-clamp-2">{lines[0]}</span>
        </div>
      )}

      <div className="my-5">
        <CheckInTimeline checkIns={followUp.checkIns} />
      </div>

      <div className="flex items-center justify-end gap-1.5 text-xs font-semibold text-plum-700 transition group-hover:translate-x-0.5 dark:text-marigold-300">
        {t('followup.openCheckIn')}
        <ArrowRight size={14} className="rtl:rotate-180" />
      </div>
    </button>
  );
}

/** Focused single-mother view: explicit attention banner + clear schedule + phone + ASHA visit card. */
function FocusedMotherView({
  followUp,
  tasks,
  allFollowUps,
  onBack,
  onStop,
  onOpenAllTasks,
}: {
  followUp: FollowUp;
  tasks: CommunityTask[];
  allFollowUps: FollowUp[];
  onBack: () => void;
  onStop: (reason: string) => void;
  onOpenAllTasks: () => void;
}) {
  const { t } = useI18n();
  const { urgent, lines } = useAttentionReasons(followUp);
  const visibleTasks = tasks.filter((item) => item.status !== 'closed');

  return (
    <div className="space-y-4">
      {/* Top navigation bar */}
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-plum-900/10 bg-paper-50 px-4 py-3 dark:border-white/10 dark:bg-plum-900/60">
        <div className="flex flex-wrap items-center gap-3">
          <button
            type="button"
            onClick={onBack}
            className="inline-flex h-9 items-center gap-1.5 rounded-full border border-plum-900/15 bg-white px-3.5 text-xs font-semibold text-plum-900 shadow-xs transition hover:bg-plum-900/[0.04] dark:border-white/15 dark:bg-plum-950 dark:text-paper-50"
          >
            <ArrowLeft size={14} className="rtl:rotate-180" />
            {t('followup.backToMothers')}
          </button>
          <h2 className="font-display text-3xl leading-none text-plum-900 dark:text-paper-50">{followUp.motherName}</h2>
        </div>

        <details className="relative">
          <summary className="cursor-pointer list-none rounded-full border border-plum-900/12 bg-white px-3.5 py-1.5 text-xs font-semibold text-ink-soft hover:text-plum-900 dark:border-white/15 dark:bg-plum-950 dark:text-paper-200">
            {t('followup.manage')}
          </summary>
          <div className="absolute end-0 z-20 mt-2 w-60 space-y-2.5 rounded-2xl border border-plum-900/12 bg-white p-3.5 text-xs shadow-lg dark:border-white/15 dark:bg-plum-950">
            <p className="text-ink-soft dark:text-paper-300">
              <span dir="ltr">{maskPhone(followUp.phone)}</span> · {LOCALES.find((l) => l.locale === followUp.language)?.native}
            </p>
            {followUp.status === 'active' && (
              <button
                type="button"
                onClick={() => {
                  const reason = window.prompt(t('followup.stopPrompt'));
                  if (reason) onStop(reason);
                }}
                className="w-full rounded-xl border border-alert/30 bg-alert-soft/60 py-2 font-semibold text-alert transition hover:bg-alert-soft"
              >
                {t('followup.stopFollowUp')}
              </button>
            )}
          </div>
        </details>
      </div>

      {/* Explicit "Why she needs attention" banner right at the top when opened */}
      {lines.length > 0 && (
        <div
          role="region"
          aria-label={t('followup.whyAttentionTitle', { name: followUp.motherName })}
          className={clsx(
            'rounded-2xl border p-4 shadow-xs',
            urgent
              ? 'border-alert/35 bg-alert-soft/90 text-alert dark:bg-alert/18 dark:text-paper-50'
              : 'border-pending/30 bg-pending-soft text-pending',
          )}
        >
          <p className="flex items-center gap-2 text-sm font-bold">
            <AlertTriangle size={16} className="shrink-0" />
            {t('followup.whyAttentionTitle', { name: followUp.motherName })}
          </p>
          <ul className="mt-2 space-y-1 ps-6 text-sm font-medium list-disc">
            {lines.map((line) => (
              <li key={line}>{line}</li>
            ))}
          </ul>
        </div>
      )}

      {/* Self-explanatory scheduled check-in progress */}
      <CheckInTimeline checkIns={followUp.checkIns} compact />

      {/* Focused stage: phone check-in + ASHA home visit card */}
      <div
        className={clsx(
          'grid grid-cols-1 gap-6 items-start',
          visibleTasks.length > 0 ? 'lg:grid-cols-[minmax(0,430px)_minmax(0,1fr)]' : 'justify-items-center',
        )}
      >
        <PhoneSimulator followUp={followUp} />

        {visibleTasks.length > 0 && (
          <section
            aria-label={t('followup.ashaTasks')}
            className="w-full rounded-[26px] border border-plum-900/10 bg-paper-50 p-5 shadow-xs dark:border-white/12 dark:bg-plum-900/60"
          >
            <div className="mb-4 flex flex-wrap items-start justify-between gap-2">
              <div>
                <h3 className="flex items-center gap-2 font-display text-2xl leading-none text-plum-900 dark:text-paper-50">
                  <Users size={18} /> {t('followup.ashaTasks')}
                </h3>
                <p className="mt-1 text-xs text-ink-soft dark:text-paper-300">{t('followup.ashaSubtitle')}</p>
              </div>
              {visibleTasks.some((i) => i.status === 'acknowledged') && (
                <button
                  type="button"
                  onClick={onOpenAllTasks}
                  className="rounded-full bg-plum-800/10 px-3 py-1 text-xs font-semibold text-plum-800 dark:bg-white/10 dark:text-marigold-300"
                >
                  {t('followup.tabOnWay')} · {visibleTasks.filter((i) => i.status === 'acknowledged').length}
                </button>
              )}
            </div>
            <div className="space-y-3">
              {visibleTasks.map((item) => (
                <TaskCard key={item.id} item={item} followUps={allFollowUps} />
              ))}
            </div>
          </section>
        )}
      </div>
    </div>
  );
}

function PhoneSimulator({ followUp }: { followUp: FollowUp }) {
  const { t, locale: uiLocale, rtl: uiRtl, describeError } = useI18n();
  const reply = useFollowUpReply();
  const [text, setText] = useState('');
  const feed = useRef<HTMLDivElement>(null);
  const messages = followUp.messages.filter((m) => !m.recipient);
  const lastOut = [...messages].reverse().find((m) => m.direction === 'out');
  const waiting = followUp.checkIns.find((c) => c.status === 'in_progress');
  const rtl = isRTL(followUp.language);
  const call = followUp.channel === 'voice';
  const setLanguage = useFollowUpLanguage();
  // The mother's messages stay in her language; the nurse reads each one in
  // hers underneath (catalogue wording, never a guess).
  const translate = uiLocale !== followUp.language;
  const revision = messages.length * 100 + followUp.messages.filter((m) => m.language !== followUp.language).length;
  const translation = useFollowUpTranslation(followUp.id, uiLocale, translate, revision + followUp.language.length);

  useEffect(() => {
    if (feed.current) {
      feed.current.scrollTop = feed.current.scrollHeight;
    }
  }, [messages.length]);

  const spokenId = useRef<string | null>(null);
  useEffect(() => {
    if (!call) return;
    if (spokenId.current === null) {
      spokenId.current = lastOut?.id ?? '';
      return;
    }
    if (!lastOut || lastOut.id === spokenId.current) return;
    spokenId.current = lastOut.id;
    void speak({ text: lastOut.text, language: followUp.language });
  }, [call, lastOut, followUp.language]);

  return (
    <section
      aria-label={t('followup.conversationAria', { name: followUp.motherName })}
      className="w-full max-w-[430px]"
    >
      <div className="overflow-hidden rounded-[34px] border-[5px] border-plum-900 bg-white shadow-[0_24px_60px_-28px_rgb(23_7_18/0.45)] dark:border-white/18 dark:bg-plum-950">
        <div className="bg-[#1f5c4b] px-4 pb-3.5 pt-3 text-white">
          <div className="mx-auto mb-2.5 h-1 w-12 rounded-full bg-white/25" aria-hidden="true" />
          <div className="flex items-center gap-3">
            <span className="grid size-9 shrink-0 place-items-center rounded-full bg-white/18">
              <Phone size={16} />
            </span>
            <div className="min-w-0 leading-tight">
              <p className="truncate text-sm font-semibold">{followUp.facility}</p>
              <p className="truncate text-xs text-white/85">
                {followUp.motherName}{call ? ` · ${t('followup.voiceCall')}` : ''}
              </p>
            </div>
            {followUp.status === 'active' && (
              <select
                aria-label={t('followup.motherLanguage')}
                title={t('followup.motherLanguage')}
                value={followUp.language}
                onChange={(e) => setLanguage.mutate({ followUpId: followUp.id, language: e.target.value as Locale })}
                className="ms-auto h-8 max-w-[8rem] rounded-full bg-white/15 px-2.5 text-xs font-medium text-white"
              >
                {LOCALES.map((l) => (
                  <option key={l.locale} value={l.locale} className="text-ink">
                    {l.native}
                  </option>
                ))}
              </select>
            )}
          </div>
        </div>

        <div
          ref={feed}
          className="h-[380px] space-y-3 overflow-y-auto bg-[#f4efe6] px-4 py-4 text-[0.95rem] dark:bg-plum-900/70"
          dir={rtl ? 'rtl' : 'ltr'}
          lang={followUp.language}
        >
          {messages.length === 0 && (
            <p
              className="mx-auto mt-12 max-w-[82%] rounded-2xl border border-plum-900/8 bg-white/90 p-4 text-center text-sm text-ink-soft shadow-xs dark:border-white/10 dark:bg-plum-950/85 dark:text-paper-200"
              dir={uiRtl ? 'rtl' : 'ltr'}
              lang={uiLocale}
            >
              {t('followup.firstCheckIn', { day: day(followUp.checkIns[0]!.dueAt), time: clock(followUp.checkIns[0]!.dueAt) })}
            </p>
          )}

          {messages.map((m) => (
            <div key={m.id} className={clsx('flex flex-col', m.direction === 'in' ? 'items-end' : 'items-start')}>
              <div
                className={clsx(
                  'max-w-[85%] rounded-2xl px-3.5 py-2.5 shadow-xs',
                  m.direction === 'in'
                    ? 'rounded-tr-sm bg-[#d9fdd3] text-ink'
                    : m.kind === 'danger'
                      ? 'rounded-tl-sm bg-alert text-white'
                      : 'rounded-tl-sm bg-white text-ink',
                )}
              >
                {call && m.direction === 'out' && (
                  <span
                    className={clsx(
                      'mb-0.5 block text-[10px] font-semibold uppercase tracking-wide',
                      m.kind === 'danger' ? 'text-white/90' : 'text-ink-soft',
                    )}
                    dir={uiRtl ? 'rtl' : 'ltr'}
                    lang={uiLocale}
                  >
                    {t('followup.spoken')}
                  </span>
                )}
                <p className="whitespace-pre-line leading-relaxed">{m.text}</p>
                {translate && translation.data?.messages[m.id] && (
                  <p
                    className={clsx(
                      'mt-1.5 whitespace-pre-line border-t pt-1.5 text-[0.8rem] leading-snug',
                      m.kind === 'danger' && m.direction === 'out' ? 'border-white/30 text-white/90' : 'border-plum-900/10 text-ink-soft',
                    )}
                    dir={uiRtl ? 'rtl' : 'ltr'}
                    lang={uiLocale}
                  >
                    {translation.data.messages[m.id]}
                  </p>
                )}
                <span
                  className={clsx(
                    'mt-1 block text-end text-[10px]',
                    m.kind === 'danger' && m.direction === 'out' ? 'text-white/80' : 'text-ink-soft',
                  )}
                  dir="ltr"
                >
                  {clock(m.at)}
                </span>
              </div>

              {m.id === lastOut?.id && m.buttons && waiting && (
                <div className="mt-2 flex flex-wrap gap-2">
                  {m.buttons.map((b, i) => (
                    <button
                      key={b.id}
                      type="button"
                      disabled={reply.isPending}
                      onClick={() => reply.mutate({ followUpId: followUp.id, buttonId: b.id })}
                      aria-label={call ? t('followup.pressOption', { n: i + 1, title: b.title }) : b.title}
                      className="min-h-10 rounded-full border border-[#1f5c4b]/25 bg-white px-5 text-sm font-semibold text-[#1f5c4b] shadow-xs transition hover:bg-[#f1faf4]"
                    >
                      {call ? (
                        <>
                          <span className="font-mono">{i + 1}</span> · {b.title}
                        </>
                      ) : (
                        b.title
                      )}
                    </button>
                  ))}
                </div>
              )}
            </div>
          ))}
          {reply.isPending && (
            <div className="flex items-start" role="status" aria-live="polite">
              <span className="rounded-2xl rounded-tl-sm bg-white px-3.5 py-2 text-xs text-ink-soft shadow-xs" dir={uiRtl ? 'rtl' : 'ltr'} lang={uiLocale}>
                {t('followup.typing')}
              </span>
            </div>
          )}
        </div>

        {reply.error && (
          <div className="border-t border-plum-900/8 bg-white px-3 py-2 dark:border-white/10 dark:bg-plum-950">
            <ErrorNote>{describeError(reply.error)}</ErrorNote>
          </div>
        )}

        <form
          className="flex gap-2 border-t border-plum-900/8 bg-paper-50 p-2.5 dark:border-white/10 dark:bg-plum-950"
          onSubmit={(e) => {
            e.preventDefault();
            if (!text.trim()) return;
            reply.mutate({ followUpId: followUp.id, text }, { onSuccess: () => setText('') });
          }}
        >
          <label htmlFor="mother-reply" className="sr-only">
            {t('followup.motherReplyLabel')}
          </label>
          <input
            id="mother-reply"
            value={text}
            onChange={(e) => setText(e.target.value)}
            dir={rtl ? 'rtl' : 'ltr'}
            lang={followUp.language}
            placeholder={waiting ? t('followup.typeReply') : t('followup.writeAnyTime')}
            disabled={followUp.status !== 'active'}
            className="h-10 min-w-0 flex-1 rounded-full border border-plum-900/12 bg-white px-4 text-sm text-ink placeholder:text-ink-soft focus:border-[#1f5c4b] focus:outline-none dark:border-white/15 dark:bg-plum-900 dark:text-paper-50 dark:placeholder:text-paper-400"
          />
          <button
            type="submit"
            disabled={!text.trim()}
            className="h-10 rounded-full bg-[#1f5c4b] px-4 text-xs font-semibold text-white transition hover:bg-[#18493b] disabled:opacity-40"
          >
            {t('common.send')}
          </button>
        </form>
      </div>
    </section>
  );
}

const NOTIFIED_KEYS: Record<string, I18nKey> = {
  queued: 'followup.notified.queued',
  sending: 'followup.notified.sending',
  sent: 'followup.viewAshaMessage',
  delivered: 'followup.viewAshaMessage',
  read: 'followup.viewAshaMessage',
  failed: 'followup.notified.failed',
  cancelled: 'followup.notified.cancelled',
};

function ashaMessage(followUps: FollowUp[], task: CommunityTask) {
  return followUps.find((f) => f.id === task.followUpId)?.messages.find((m) => m.taskId === task.id && m.kind !== 'asha_thanks');
}

function AshaMessage({ task, message }: { task: CommunityTask; message?: FollowUpMessage }) {
  const { t } = useI18n();
  if (!task.notification) {
    return task.asha ? <p className="mt-1.5 text-xs text-ink-soft dark:text-paper-400">{t('followup.noAshaMobile')}</p> : null;
  }
  const key = NOTIFIED_KEYS[task.notification];
  return (
    <details className="mt-3 rounded-xl bg-paper-100 px-3.5 py-2 text-xs dark:bg-white/5">
      <summary className={clsx('cursor-pointer font-semibold', task.notification === 'failed' ? 'text-alert' : 'text-plum-800 dark:text-marigold-300')}>
        {key ? t(key) : task.notification}
      </summary>
      {message && (
        <p className="mt-1.5 whitespace-pre-line text-ink dark:text-paper-100" lang={message.language} dir={isRTL(message.language) ? 'rtl' : 'ltr'}>
          {message.text}
        </p>
      )}
    </details>
  );
}

function TaskCard({ item, followUps }: { item: CommunityTask; followUps: FollowUp[] }) {
  const { t, dangerSign } = useI18n();
  const event = useTaskEvent();
  const urgent = item.priority === 'urgent';

  const stageBadge =
    item.status === 'visited'
      ? { label: t('followup.statusVisitedBadge'), tone: 'ok' as const }
      : item.status === 'referred'
        ? { label: t('followup.statusReferredBadge'), tone: 'alert' as const }
        : item.status === 'acknowledged'
          ? { label: t('followup.statusOnWayBadge'), tone: 'info' as const }
          : null;

  return (
    <article
      className={clsx(
        'relative overflow-hidden rounded-2xl border bg-white p-4 shadow-xs dark:bg-plum-950',
        urgent && item.status !== 'visited' ? 'border-alert/35' : 'border-plum-900/10 dark:border-white/10',
      )}
    >
      {urgent && item.status !== 'visited' && <span className="absolute inset-y-0 start-0 w-1 bg-alert" aria-hidden="true" />}

      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-1.5">
          <Badge tone={urgent ? 'alert' : 'pending'}>
            {urgent ? t('followup.urgent') : t('followup.routine')}
          </Badge>
          {stageBadge && (
            <Badge tone={stageBadge.tone} icon={false}>
              {stageBadge.label}
            </Badge>
          )}
        </div>
        <span className="font-mono text-[11px] text-ink-soft dark:text-paper-400" dir="ltr">
          {clock(item.createdAt)}
        </span>
      </div>

      <p className="mt-2.5 font-display text-2xl leading-none text-plum-900 dark:text-paper-50">{item.motherName}</p>
      <p className="mt-1 text-sm font-medium text-ink dark:text-paper-200">
        {item.kind === 'danger_sign'
          ? item.dangerSigns.map((d) => dangerSign(d)).join('; ')
          : item.kind === 'unreachable'
            ? t('followup.unreachableVisit')
            : t('followup.unclearVisit')}
      </p>

      {item.asha && (
        <p className="mt-1 text-xs text-ink-soft dark:text-paper-400">
          {t('followup.ashaPrefix', { name: item.asha.name })}
          {item.asha.village ? ` · ${item.asha.village}` : ''}
        </p>
      )}

      <AshaMessage task={item} message={ashaMessage(followUps, item)} />

      <div className="mt-3.5 border-t border-plum-900/8 pt-3 dark:border-white/10">
        <p className="mb-2 text-[11px] font-semibold uppercase tracking-wide text-ink-soft dark:text-paper-400">
          {t('followup.updateActionPrompt')}
        </p>
        <div className="flex flex-wrap gap-2">
          {item.status === 'open' && (
            <Button size="sm" variant="plum" onClick={() => event.mutate({ task: item, type: 'acknowledge' })}>
              {t('followup.btnConfirmAlert')}
            </Button>
          )}
          {(item.status === 'open' || item.status === 'acknowledged') && (
            <>
              <Button size="sm" variant="outline" onClick={() => event.mutate({ task: item, type: 'visited' })}>
                {t('followup.btnCheckedHome')}
              </Button>
              <Button size="sm" variant="danger" onClick={() => event.mutate({ task: item, type: 'referred' })}>
                {t('followup.btnSentHospital')}
              </Button>
            </>
          )}
          <Button
            size="sm"
            variant="ghost"
            onClick={() => {
              const note = window.prompt(t('followup.whatWasDone'));
              if (note) event.mutate({ task: item, type: 'close', note });
            }}
          >
            {t('followup.btnCloseNote')}
          </Button>
        </div>
      </div>
    </article>
  );
}

/** Focused ASHA home-visits view with plain-language stages and helper explanations. */
function TaskBoard({ tasks, followUps }: { tasks: CommunityTask[]; followUps: FollowUp[] }) {
  const { t, describeError } = useI18n();
  const event = useTaskEvent();
  const newItems = tasks.filter((i) => i.status === 'open');
  const ackItems = tasks.filter((i) => i.status === 'acknowledged');
  const doneItems = tasks.filter((i) => i.status === 'visited' || i.status === 'referred');
  const defaultTab: TaskFilter = newItems.length > 0 ? 'new' : ackItems.length > 0 ? 'ack' : 'done';
  const [filter, setFilter] = useState<TaskFilter>(defaultTab);

  const buckets: { id: TaskFilter; label: string; hint: string; items: CommunityTask[] }[] = [
    {
      id: 'new',
      label: `${t('followup.tabNeedsVisit')} · ${newItems.length}`,
      hint: t('followup.tabNeedsVisitHint'),
      items: newItems,
    },
    {
      id: 'ack',
      label: `${t('followup.tabOnWay')} · ${ackItems.length}`,
      hint: t('followup.tabOnWayHint'),
      items: ackItems,
    },
    {
      id: 'done',
      label: `${t('followup.tabCompleted')} · ${doneItems.length}`,
      hint: t('followup.tabCompletedHint'),
      items: doneItems,
    },
  ];

  const activeBucket = buckets.find((b) => b.id === filter) ?? buckets[0]!;
  const sorted = [...activeBucket.items].sort(
    (a, b) => (a.priority === 'urgent' ? -1 : 1) - (b.priority === 'urgent' ? -1 : 1),
  );

  return (
    <section
      aria-label={t('followup.ashaTasks')}
      className="rounded-[26px] border border-plum-900/10 bg-paper-50 p-5 shadow-xs dark:border-white/10 dark:bg-plum-900/60 sm:p-6"
    >
      <div className="mb-5 space-y-2.5">
        <p className="text-sm text-ink-soft dark:text-paper-300">{t('followup.ashaSubtitle')}</p>
        <div className="flex flex-wrap gap-2">
          {buckets.map((b) => (
            <button
              key={b.id}
              type="button"
              onClick={() => setFilter(b.id)}
              className={clsx(
                'rounded-full px-4 py-1.5 text-xs font-semibold transition',
                filter === b.id
                  ? 'bg-plum-800 text-paper-50 shadow-xs dark:bg-marigold-400 dark:text-plum-950'
                  : 'border border-plum-900/12 bg-white text-ink-soft hover:text-plum-900 dark:border-white/15 dark:bg-plum-950 dark:text-paper-300',
              )}
            >
              {b.label}
            </button>
          ))}
        </div>
        <p className="text-xs font-medium text-plum-700 dark:text-marigold-300">{activeBucket.hint}</p>
      </div>

      {event.error && <div className="mb-4"><ErrorNote>{describeError(event.error)}</ErrorNote></div>}

      {sorted.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-plum-900/15 bg-white/70 py-12 text-center text-sm text-ink-soft dark:border-white/15 dark:bg-plum-950/40 dark:text-paper-300">
          {t('followup.nothingHere')}
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          {sorted.map((item) => (
            <TaskCard key={item.id} item={item} followUps={followUps} />
          ))}
        </div>
      )}
    </section>
  );
}
