import clsx from 'clsx';
import { useEffect, useRef, useState } from 'react';
import { AlertTriangle, Check, Clock, Phone, Users } from '../components/icons';
import { Badge, Button, Empty, ErrorNote } from '../components/ui';
import { useI18n, type I18nKey } from '../i18n';
import { clock, day, isRTL, LOCALES, maskPhone } from '../lib/format';
import { useClock, useFollowUpLanguage, useFollowUpReply, useFollowUps, useStopFollowUp, useTaskEvent } from '../lib/queries';
import type { CheckIn, CommunityTask, FollowUp, FollowUpMessage, Locale } from '../lib/types';
import { speak } from '../lib/voice';

export function FollowUpPage() {
  const { t, followUpStatus, describeError } = useI18n();
  const list = useFollowUps();
  const clockMutation = useClock();
  const stop = useStopFollowUp();
  const [selected, setSelected] = useState<string | null>(null);
  const followUps = list.data?.followUps ?? [];
  const current = followUps.find((f) => f.id === selected) ?? followUps[0];

  useEffect(() => {
    document.title = t('followup.docTitle');
  }, [t]);

  return (
    <div className="mx-auto max-w-[1600px] p-4 sm:px-6 sm:py-5">
      <div className="relative overflow-hidden rounded-[28px] border border-plum-900/10 bg-paper-50 p-5 shadow-xs dark:border-white/10 dark:bg-plum-900/60 sm:p-6">
        <div className="grid-paper pointer-events-none absolute inset-0 opacity-45 dark:hidden" aria-hidden="true" />
        <div className="grid-paper-dark pointer-events-none absolute inset-0 hidden opacity-40 dark:block" aria-hidden="true" />
        <div
          className="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_at_85%_8%,rgb(229_154_38/0.09),transparent_55%),radial-gradient(ellipse_at_10%_95%,rgb(127_61_102/0.08),transparent_55%)]"
          aria-hidden="true"
        />

        <div className="relative">
          <header className="mb-5 flex flex-wrap items-end justify-between gap-4 border-b border-plum-900/8 pb-5 dark:border-white/10">
            <div>
              <p className="eyebrow text-plum-600 dark:text-marigold-300">{t('followup.eyebrow')}</p>
              <h1 className="font-display text-4xl leading-none text-plum-900 dark:text-paper-50 sm:text-5xl">
                {t('followup.heading')}
              </h1>
              <p className="mt-2 max-w-2xl text-sm text-ink-soft dark:text-paper-300">
                {t('followup.channel')} <strong className="text-plum-900 dark:text-paper-100">{list.data?.channel ?? '—'}</strong>
                {list.data?.channel === 'simulator' && ` · ${t('followup.simulatorNote')}`}
              </p>
            </div>
            <Button
              variant="outline"
              onClick={() => clockMutation.mutate({ advance: 1440 })}
              loading={clockMutation.isPending}
              className="bg-white/95 dark:bg-plum-950/70 dark:text-paper-50"
            >
              <Clock size={16} /> {t('followup.advanceDay')}
            </Button>
          </header>

          {list.error && <div className="mb-4"><ErrorNote>{describeError(list.error)}</ErrorNote></div>}

          {followUps.length === 0 ? (
            <Empty>{t('followup.empty')}</Empty>
          ) : (
            <div className="grid grid-cols-1 gap-5 xl:grid-cols-[310px_minmax(0,1fr)_410px] xl:items-stretch">
              {/* Column 1: Enrolled Mothers Roster */}
              <section
                aria-label={t('followup.mothersAria')}
                className="flex flex-col overflow-hidden rounded-[22px] border border-plum-900/10 bg-white/95 shadow-xs dark:border-white/12 dark:bg-plum-950/80 xl:h-[620px]"
              >
                <div className="flex items-center justify-between border-b border-plum-900/8 px-4 py-3.5 dark:border-white/10">
                  <h2 className="font-display text-2xl leading-none text-plum-900 dark:text-paper-50">
                    {t('followup.mothersAria')}
                  </h2>
                  <span className="rounded-full bg-plum-900/8 px-2.5 py-0.5 font-mono text-[11px] font-semibold text-plum-900 dark:bg-white/10 dark:text-paper-100">
                    {followUps.length}
                  </span>
                </div>

                <div className="flex-1 space-y-2.5 overflow-y-auto p-3.5">
                  {followUps.map((f) => {
                    const activeCard = current?.id === f.id;
                    return (
                      <button
                        key={f.id}
                        type="button"
                        onClick={() => setSelected(f.id)}
                        aria-pressed={activeCard}
                        className={clsx(
                          'w-full rounded-2xl border p-4 text-start transition',
                          activeCard
                            ? 'border-plum-800 bg-plum-800 text-paper-50 shadow-sm dark:border-marigold-400/40'
                            : 'border-plum-900/10 bg-paper-50/70 text-ink hover:bg-plum-50/60 dark:border-white/10 dark:bg-plum-900/70 dark:text-paper-100 dark:hover:bg-plum-900',
                        )}
                      >
                        <div className="flex items-center justify-between gap-2">
                          <p className="truncate font-display text-2xl leading-none">{f.motherName}</p>
                          <Badge tone={f.status === 'active' ? 'ok' : 'neutral'} icon={false}>
                            {followUpStatus(f.status)}
                          </Badge>
                        </div>
                        <p className={clsx('mt-1.5 text-xs', activeCard ? 'text-paper-200' : 'text-ink-soft dark:text-paper-300')}>
                          <span dir="ltr">{maskPhone(f.phone)}</span> · {LOCALES.find((l) => l.locale === f.language)?.native}
                        </p>
                        <div className="mt-3 flex flex-wrap gap-1.5">
                          {f.checkIns.map((c) => (
                            <CheckInDot key={c.id} c={c} inverted={activeCard} />
                          ))}
                        </div>
                      </button>
                    );
                  })}
                </div>

                {current?.status === 'active' && (
                  <div className="border-t border-plum-900/8 px-4 py-3 dark:border-white/10">
                    <button
                      type="button"
                      className="w-full rounded-xl border border-plum-900/12 py-2 text-center text-xs font-semibold text-ink-soft transition hover:border-alert/35 hover:bg-alert-soft/50 hover:text-alert dark:border-white/12 dark:text-paper-300 dark:hover:bg-alert/15"
                      onClick={() => {
                        const reason = window.prompt(t('followup.stopPrompt'));
                        if (reason) stop.mutate({ followUpId: current.id, reason });
                      }}
                    >
                      {t('followup.stopFollowUp')}
                    </button>
                  </div>
                )}
              </section>

              {/* Column 2: Check-in Conversation */}
              {current && <PhoneSimulator followUp={current} />}

              {/* Column 3: ASHA Tasks */}
              <TaskBoard tasks={list.data?.tasks ?? []} followUps={list.data?.followUps ?? []} />
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

function CheckInDot({ c, inverted }: { c: CheckIn; inverted?: boolean }) {
  const { checkIn } = useI18n();
  const label = checkIn(c.label);
  const tone =
    c.outcome === 'danger'
      ? 'bg-alert text-white'
      : c.outcome === 'safe'
        ? 'bg-ok text-white'
        : c.status === 'in_progress'
          ? 'bg-marigold-400 text-plum-950'
          : c.outcome
            ? 'bg-pending-soft text-pending'
            : inverted
              ? 'bg-white/12 text-paper-200'
              : 'bg-plum-900/8 text-ink-soft dark:bg-white/10 dark:text-paper-300';
  return (
    <span title={`${label}: ${c.outcome ?? c.status}`} className={clsx('rounded-full px-2 py-0.5 text-[11px] font-semibold', tone)}>
      {label}{c.outcome === 'danger' && ' !'}
    </span>
  );
}

function PhoneSimulator({ followUp }: { followUp: FollowUp }) {
  const { t, locale: uiLocale, rtl: uiRtl, describeError } = useI18n();
  const reply = useFollowUpReply();
  const [text, setText] = useState('');
  const feed = useRef<HTMLDivElement>(null);
  // The ASHA's messages are a separate conversation, shown on her task.
  const messages = followUp.messages.filter((m) => !m.recipient);
  const lastOut = [...messages].reverse().find((m) => m.direction === 'out');
  const waiting = followUp.checkIns.find((c) => c.status === 'in_progress');
  const rtl = isRTL(followUp.language);
  const call = followUp.channel === 'voice';
  const setLanguage = useFollowUpLanguage();

  useEffect(() => {
    if (feed.current) {
      feed.current.scrollTop = feed.current.scrollHeight;
    }
  }, [messages.length]);

  // A simulated call speaks each new prompt aloud in her language, with
  // the ward's Indian voices, as the real call does.
  const spokenId = useRef<string | null>(null);
  useEffect(() => {
    if (!call) return;
    if (spokenId.current === null) {
      // What is already on the phone when the page opens is history.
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
      className="flex min-h-[500px] flex-col overflow-hidden rounded-[22px] border border-plum-900/12 bg-white shadow-xs dark:border-white/12 dark:bg-plum-950 xl:h-[620px]"
    >
      {/* Structured conversation top bar */}
      <div className="flex items-center gap-3 bg-[#1f5c4b] px-4 py-3.5 text-white">
        <span className="grid size-9 shrink-0 place-items-center rounded-full bg-white/18">
          <Phone size={17} />
        </span>
        <div className="min-w-0 leading-tight">
          <p className="truncate text-sm font-semibold">{followUp.facility}</p>
          <p className="truncate text-xs text-white/90">
            {t('followup.motherPhone', { name: followUp.motherName })} · {call ? t('followup.voiceCall') : followUp.channel}
          </p>
        </div>
        {call && followUp.status === 'active' && (
          <select
            aria-label={t('handover.languageLabel')}
            value={followUp.language}
            onChange={(e) => setLanguage.mutate({ followUpId: followUp.id, language: e.target.value as Locale })}
            className="ms-auto h-9 max-w-[8.5rem] rounded-full bg-white/15 px-2.5 text-xs font-medium text-white"
          >
            {LOCALES.map((l) => (
              <option key={l.locale} value={l.locale} className="text-ink">
                {l.native}
              </option>
            ))}
          </select>
        )}
      </div>

      {/* Chat message feed */}
      <div
        ref={feed}
        className="flex-1 space-y-2.5 overflow-y-auto bg-[#f3ede2] px-4 py-4 text-[0.95rem] dark:bg-plum-900/65"
        dir={rtl ? 'rtl' : 'ltr'}
        lang={followUp.language}
      >
        {messages.length === 0 && (
          <p
            className="mx-auto mt-10 max-w-[82%] rounded-xl border border-plum-900/8 bg-white/85 p-3.5 text-center text-sm text-ink-soft dark:border-white/10 dark:bg-plum-950/80 dark:text-paper-200"
            dir={uiRtl ? 'rtl' : 'ltr'}
            lang={uiLocale}
          >
            {t('followup.firstCheckIn', { day: day(followUp.checkIns[0]!.dueAt), time: clock(followUp.checkIns[0]!.dueAt) })}
          </p>
        )}
        {messages.map((m) => (
          <div key={m.id} className={clsx('flex flex-col', m.direction === 'in' ? 'items-end' : 'items-start')}>
            <p
              className={clsx(
                'max-w-[84%] whitespace-pre-line rounded-2xl px-3.5 py-2.5 shadow-xs',
                m.direction === 'in'
                  ? 'rounded-tr-md bg-[#d9fdd3] text-ink'
                  : m.kind === 'danger'
                    ? 'rounded-tl-md bg-alert text-white'
                    : 'rounded-tl-md bg-white text-ink',
              )}
            >
              {call && m.direction === 'out' && (
                <span
                  className={clsx('mb-0.5 block text-[10px] font-semibold uppercase tracking-wide', m.kind === 'danger' ? 'text-white/90' : 'text-ink-soft')}
                  dir={uiRtl ? 'rtl' : 'ltr'}
                  lang={uiLocale}
                >
                  {t('followup.spoken')}
                </span>
              )}
              {m.text}
            </p>
            <span className="mt-0.5 px-1 text-[10px] text-ink-soft dark:text-paper-300" dir="ltr">
              {clock(m.at)}
              {m.direction === 'out' && ` · ${m.status}`}
              {m.template && ` · ${t('followup.template')}`}
            </span>
            {m.id === lastOut?.id && m.buttons && waiting && (
              <div className="mt-1.5 flex flex-wrap gap-2">
                {m.buttons.map((b, i) => (
                  <button
                    key={b.id}
                    type="button"
                    disabled={reply.isPending}
                    onClick={() => reply.mutate({ followUpId: followUp.id, buttonId: b.id })}
                    aria-label={call ? t('followup.pressOption', { n: i + 1, title: b.title }) : b.title}
                    className="min-h-11 rounded-xl border border-[#1f5c4b]/20 bg-white px-5 font-semibold text-[#1f5c4b] shadow-xs transition hover:bg-[#f4fbf6]"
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
      </div>

      {reply.error && (
        <div className="border-t border-plum-900/8 bg-white px-3 py-2 dark:border-white/10 dark:bg-plum-950">
          <ErrorNote>{describeError(reply.error)}</ErrorNote>
        </div>
      )}

      {/* Docked message composer */}
      <form
        className="flex gap-2 border-t border-plum-900/10 bg-paper-50 p-3 dark:border-white/10 dark:bg-plum-950"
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
          placeholder={waiting ? t('followup.typeReply') : t('followup.noCheckInWaiting')}
          disabled={followUp.status !== 'active'}
          className="h-11 min-w-0 flex-1 rounded-full border border-plum-900/12 bg-white px-4 text-sm text-ink placeholder:text-ink-soft focus:border-[#1f5c4b] focus:outline-none dark:border-white/15 dark:bg-plum-900 dark:text-paper-50 dark:placeholder:text-paper-400"
        />
        <button
          type="submit"
          disabled={!text.trim()}
          className="h-11 rounded-full bg-[#1f5c4b] px-5 text-sm font-semibold text-white transition hover:bg-[#18493b] disabled:opacity-40"
        >
          {t('common.send')}
        </button>
      </form>
    </section>
  );
}

const COLUMNS: { status: CommunityTask['status'][]; titleKey: I18nKey }[] = [
  { status: ['open'], titleKey: 'followup.colNew' },
  { status: ['acknowledged'], titleKey: 'followup.colAck' },
  { status: ['visited', 'referred'], titleKey: 'followup.colVisitedReferred' },
];

const NOTIFIED_KEYS: Record<string, I18nKey> = {
  queued: 'followup.notified.queued',
  sending: 'followup.notified.sending',
  sent: 'followup.notified.sent',
  delivered: 'followup.notified.delivered',
  read: 'followup.notified.read',
  failed: 'followup.notified.failed',
  cancelled: 'followup.notified.cancelled',
};

function ashaMessage(followUps: FollowUp[], t: CommunityTask) {
  return followUps.find((f) => f.id === t.followUpId)?.messages.find((m) => m.taskId === t.id && m.kind !== 'asha_thanks');
}

function AshaMessage({ task, message }: { task: CommunityTask; message?: FollowUpMessage }) {
  const { t } = useI18n();
  if (!task.notification) {
    return task.asha ? <p className="mt-1 text-xs text-ink-soft dark:text-paper-400">{t('followup.noAshaMobile')}</p> : null;
  }
  const key = NOTIFIED_KEYS[task.notification];
  return (
    <details className="mt-2 rounded-xl bg-plum-900/[0.04] px-3 py-2 text-xs dark:bg-white/5">
      <summary className={clsx('cursor-pointer font-semibold', task.notification === 'failed' ? 'text-alert' : 'text-ink-soft dark:text-paper-300')}>
        {key ? t(key) : task.notification}
      </summary>
      {message && (
        <p className="mt-1.5 whitespace-pre-line" lang={message.language} dir={isRTL(message.language) ? 'rtl' : 'ltr'}>
          {message.text}
        </p>
      )}
    </details>
  );
}

function TaskBoard({ tasks, followUps }: { tasks: CommunityTask[]; followUps: FollowUp[] }) {
  const { t, dangerSign, describeError } = useI18n();
  const event = useTaskEvent();
  const closed = tasks.filter((item) => item.status === 'closed');
  const activeCount = tasks.length - closed.length;

  return (
    <section
      aria-label={t('followup.ashaTasks')}
      className="flex min-w-0 flex-col overflow-hidden rounded-[22px] border border-plum-900/10 bg-white/95 shadow-xs dark:border-white/12 dark:bg-plum-950/80 xl:h-[620px]"
    >
      <div className="flex items-center justify-between border-b border-plum-900/8 px-4 py-3.5 dark:border-white/10">
        <h2 className="flex items-center gap-2 font-display text-2xl leading-none text-plum-900 dark:text-paper-50">
          <Users size={18} /> {t('followup.ashaTasks')}
        </h2>
        <span className="rounded-full bg-plum-900/8 px-2.5 py-0.5 font-mono text-[11px] font-semibold text-plum-900 dark:bg-white/10 dark:text-paper-100">
          {activeCount}
        </span>
      </div>

      <div className="flex-1 space-y-3 overflow-y-auto p-3.5">
        {event.error && <ErrorNote>{describeError(event.error)}</ErrorNote>}

        {COLUMNS.map((col) => {
          const items = tasks
            .filter((item) => col.status.includes(item.status))
            .sort((a, b) => (a.priority === 'urgent' ? -1 : 1) - (b.priority === 'urgent' ? -1 : 1));

          if (items.length === 0) {
            return (
              <div
                key={col.titleKey}
                className="flex items-center justify-between rounded-2xl border border-plum-900/8 bg-paper-50/75 px-3.5 py-2.5 dark:border-white/10 dark:bg-plum-900/40"
              >
                <p className="text-xs font-semibold text-ink-soft dark:text-paper-300">
                  {t(col.titleKey)} · 0
                </p>
                <span className="text-xs text-ink-soft dark:text-paper-400">{t('followup.nothingHere')}</span>
              </div>
            );
          }

          return (
            <div
              key={col.titleKey}
              className="rounded-2xl border border-plum-900/8 bg-paper-50/85 p-3 dark:border-white/10 dark:bg-plum-900/50"
            >
              <p className="mb-2.5 px-1 text-xs font-semibold uppercase tracking-wider text-ink-soft dark:text-paper-300">
                {t(col.titleKey)} · {items.length}
              </p>
              <div className="space-y-2.5">
                {items.map((item) => (
                  <article
                    key={item.id}
                    className="rounded-xl border border-plum-900/8 bg-white p-3.5 shadow-xs dark:border-white/10 dark:bg-plum-950"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <Badge tone={item.priority === 'urgent' ? 'alert' : 'pending'}>
                        {item.priority === 'urgent' ? t('followup.urgent') : t('followup.routine')}
                      </Badge>
                      <span className="font-mono text-[11px] text-ink-soft dark:text-paper-400" dir="ltr">
                        {clock(item.createdAt)}
                      </span>
                    </div>
                    <p className="mt-2 font-display text-xl leading-tight text-plum-900 dark:text-paper-50">{item.motherName}</p>
                    <p className="mt-0.5 text-sm text-ink-soft dark:text-paper-300">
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
                    <div className="mt-3 flex flex-wrap gap-1.5">
                      {item.status === 'open' && (
                        <Button size="sm" variant="plum" onClick={() => event.mutate({ task: item, type: 'acknowledge' })}>
                          {t('common.acknowledge')}
                        </Button>
                      )}
                      {(item.status === 'open' || item.status === 'acknowledged') && (
                        <>
                          <Button size="sm" variant="outline" onClick={() => event.mutate({ task: item, type: 'visited' })}>
                            {t('followup.visited')}
                          </Button>
                          <Button size="sm" variant="danger" onClick={() => event.mutate({ task: item, type: 'referred' })}>
                            {t('followup.referred')}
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
                        {t('common.close')}
                      </Button>
                    </div>
                  </article>
                ))}
              </div>
            </div>
          );
        })}

        {closed.length > 0 && (
          <details className="rounded-2xl border border-plum-900/8 bg-paper-50/75 p-3 text-sm dark:border-white/10 dark:bg-plum-900/40">
            <summary className="cursor-pointer font-semibold">{t('followup.closedCount', { n: closed.length })}</summary>
            <ul className="mt-2 space-y-1">
              {closed.map((item) => (
                <li key={item.id} className="flex items-center gap-2 text-ink-soft dark:text-paper-300">
                  {item.kind === 'danger_sign' ? <AlertTriangle size={14} /> : <Check size={14} />}
                  {item.motherName} · {item.events.at(-1)?.note}
                </li>
              ))}
            </ul>
          </details>
        )}
      </div>
    </section>
  );
}
