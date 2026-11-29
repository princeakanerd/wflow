import clsx from 'clsx';
import { useEffect, useRef, useState } from 'react';
import { AlertTriangle, Check, Clock, Phone, Users } from '../components/icons';
import { Badge, Button, Empty, ErrorNote } from '../components/ui';
import { useI18n, type I18nKey } from '../i18n';
import { clock, day, isRTL, LOCALES, maskPhone } from '../lib/format';
import { useClock, useFollowUpReply, useFollowUps, useStopFollowUp, useFollowUpLanguage, useTaskEvent } from '../lib/queries';
import type { CheckIn, CommunityTask, FollowUp, FollowUpMessage, Locale } from '../lib/types';
import { speak } from '../lib/voice';

export function FollowUpPage() {
  const { t, followUpStatus, describeError } = useI18n();
  const list = useFollowUps();
  const clockMutation = useClock();
  const [selected, setSelected] = useState<string | null>(null);
  const followUps = list.data?.followUps ?? [];
  const current = followUps.find((f) => f.id === selected) ?? followUps[0];

  useEffect(() => {
    document.title = t('followup.docTitle');
  }, [t]);

  return (
    <div className="p-4 sm:p-6">
      <header className="mb-5 flex flex-wrap items-end justify-between gap-4">
        <div>
          <p className="eyebrow text-plum-500 dark:text-marigold-300">{t('followup.eyebrow')}</p>
          <h1 className="font-display text-5xl leading-none text-plum-900 dark:text-paper-50">{t('followup.heading')}</h1>
          <p className="mt-2 max-w-2xl text-ink-soft dark:text-paper-300">
            {t('followup.channel')} <strong>{list.data?.channel ?? '—'}</strong>
            {list.data?.channel === 'simulator' && ` · ${t('followup.simulatorNote')}`}
          </p>
        </div>
        <Button variant="outline" onClick={() => clockMutation.mutate({ advance: 1440 })} loading={clockMutation.isPending} className="dark:text-paper-50">
          <Clock size={16} /> {t('followup.advanceDay')}
        </Button>
      </header>
      {list.error && <ErrorNote>{describeError(list.error)}</ErrorNote>}

      {followUps.length === 0 ? (
        <Empty>
          {t('followup.empty')}
        </Empty>
      ) : (
        <div className="grid grid-cols-1 gap-5 xl:grid-cols-[320px_minmax(0,420px)_1fr]">
          <section aria-label={t('followup.mothersAria')} className="space-y-2">
            {followUps.map((f) => (
              <button key={f.id} type="button" onClick={() => setSelected(f.id)} aria-pressed={current?.id === f.id}
                className={clsx('w-full rounded-[22px] p-4 text-left transition', current?.id === f.id ? 'bg-plum-800 text-paper-50 shadow-lg' : 'bg-white shadow-sm hover:shadow-md dark:bg-plum-900')}>
                <div className="flex items-center justify-between">
                  <p className="text-lg font-semibold">{f.motherName}</p>
                  <Badge tone={f.status === 'active' ? 'ok' : 'neutral'} icon={false}>{followUpStatus(f.status)}</Badge>
                </div>
                <p className="mt-0.5 text-sm opacity-75"><span dir="ltr">{maskPhone(f.phone)}</span> · {LOCALES.find((l) => l.locale === f.language)?.native}</p>
                <div className="mt-3 flex gap-1.5">
                  {f.checkIns.map((c) => <CheckInDot key={c.id} c={c} />)}
                </div>
              </button>
            ))}
          </section>
          {current && <PhoneSimulator followUp={current} />}
          <TaskBoard tasks={list.data?.tasks ?? []} followUps={list.data?.followUps ?? []} />
        </div>
      )}
    </div>
  );
}

function CheckInDot({ c }: { c: CheckIn }) {
  const { checkIn } = useI18n();
  const label = checkIn(c.label);
  const tone = c.outcome === 'danger' ? 'bg-alert text-white' : c.outcome === 'safe' ? 'bg-ok text-white'
    : c.status === 'in_progress' ? 'bg-marigold-400 text-plum-950' : c.outcome ? 'bg-pending-soft text-pending' : 'bg-plum-900/10 dark:bg-white/10';
  return (
    <span title={`${label}: ${c.outcome ?? c.status}`} className={clsx('rounded-full px-2 py-0.5 text-[11px] font-semibold', tone)}>
      {label}{c.outcome === 'danger' && ' !'}
    </span>
  );
}

function PhoneSimulator({ followUp }: { followUp: FollowUp }) {
  const { t, locale: uiLocale, rtl: uiRtl, describeError } = useI18n();
  const reply = useFollowUpReply();
  const stop = useStopFollowUp();
  const [text, setText] = useState('');
  const end = useRef<HTMLDivElement>(null);
  // The ASHA's messages are a separate conversation, shown on her task.
  const messages = followUp.messages.filter((m) => !m.recipient);
  const lastOut = [...messages].reverse().find((m) => m.direction === 'out');
  const waiting = followUp.checkIns.find((c) => c.status === 'in_progress');
  const rtl = isRTL(followUp.language);
  const call = followUp.channel === 'voice';
  const setLanguage = useFollowUpLanguage();

  useEffect(() => {
    end.current?.scrollIntoView({ block: 'end' });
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
    <section aria-label={t('followup.conversationAria', { name: followUp.motherName })} className="mx-auto w-full max-w-[420px]">
      <div className="rounded-[46px] bg-plum-950 p-3 shadow-2xl">
        <div className="flex h-[640px] flex-col overflow-hidden rounded-[36px] bg-[#efe7dc]">
          <div className="flex items-center gap-3 bg-[#1f5c4b] px-4 pb-3 pt-8 text-white">
            <span className="grid size-10 place-items-center rounded-full bg-white/20"><Phone size={18} /></span>
            <div className="min-w-0 leading-tight">
              <p className="truncate font-semibold">{followUp.facility}</p>
              <p className="text-xs opacity-75">{t('followup.motherPhone', { name: followUp.motherName })} · {call ? t('followup.voiceCall') : followUp.channel}</p>
            </div>
            {call && followUp.status === 'active' && (
              <select aria-label={t('handover.languageLabel')} value={followUp.language}
                onChange={(e) => setLanguage.mutate({ followUpId: followUp.id, language: e.target.value as Locale })}
                className="ml-auto h-9 max-w-[8.5rem] rounded-full bg-white/15 px-2 text-xs text-white">
                {LOCALES.map((l) => <option key={l.locale} value={l.locale} className="text-ink">{l.native}</option>)}
              </select>
            )}
          </div>
          <div className="flex-1 space-y-2 overflow-y-auto px-3 py-4 text-[0.95rem]" dir={rtl ? 'rtl' : 'ltr'} lang={followUp.language}>
            {messages.length === 0 && (
              <p className="mx-auto mt-10 max-w-[80%] rounded-xl bg-white/70 p-3 text-center text-sm text-ink-soft" dir={uiRtl ? 'rtl' : 'ltr'} lang={uiLocale}>
                {t('followup.firstCheckIn', { day: day(followUp.checkIns[0]!.dueAt), time: clock(followUp.checkIns[0]!.dueAt) })}
              </p>
            )}
            {messages.map((m) => (
              <div key={m.id} className={clsx('flex flex-col', m.direction === 'in' ? 'items-end' : 'items-start')}>
                <p className={clsx('max-w-[86%] whitespace-pre-line rounded-2xl px-3.5 py-2 shadow-sm',
                  m.direction === 'in' ? 'rounded-tr-md bg-[#d9fdd3]' : m.kind === 'danger' ? 'rounded-tl-md bg-alert text-white' : 'rounded-tl-md bg-white')}>
                  {call && m.direction === 'out' && <span className="mb-0.5 block text-[10px] font-semibold uppercase tracking-wide opacity-60" dir={uiRtl ? 'rtl' : 'ltr'} lang={uiLocale}>{t('followup.spoken')}</span>}
                  {m.text}
                </p>
                <span className="mt-0.5 px-1 text-[10px] text-ink-soft" dir="ltr">
                  {clock(m.at)}{m.direction === 'out' && ` · ${m.status}`}{m.template && ` · ${t('followup.template')}`}
                </span>
                {m.id === lastOut?.id && m.buttons && waiting && (
                  <div className="mt-1 flex gap-2">
                    {m.buttons.map((b, i) => (
                      <button key={b.id} type="button" disabled={reply.isPending}
                        onClick={() => reply.mutate({ followUpId: followUp.id, buttonId: b.id })}
                        aria-label={call ? t('followup.pressOption', { n: i + 1, title: b.title }) : b.title}
                        className="min-h-11 rounded-xl bg-white px-5 font-semibold text-[#1f5c4b] shadow-sm hover:bg-[#f4fbf6]">
                        {call ? <><span className="font-mono">{i + 1}</span> · {b.title}</> : b.title}
                      </button>
                    ))}
                  </div>
                )}
              </div>
            ))}
            <div ref={end} />
          </div>
          <form className="flex gap-2 bg-[#f0f0f0] p-2.5" onSubmit={(e) => {
            e.preventDefault();
            if (!text.trim()) return;
            reply.mutate({ followUpId: followUp.id, text }, { onSuccess: () => setText('') });
          }}>
            <label htmlFor="mother-reply" className="sr-only">{t('followup.motherReplyLabel')}</label>
            <input id="mother-reply" value={text} onChange={(e) => setText(e.target.value)} dir={rtl ? 'rtl' : 'ltr'} lang={followUp.language}
              placeholder={waiting ? t('followup.typeReply') : t('followup.noCheckInWaiting')} disabled={followUp.status !== 'active'}
              className="h-11 min-w-0 flex-1 rounded-full bg-white px-4 text-ink placeholder:text-ink-soft/60 focus:outline-none" />
            <button type="submit" disabled={!text.trim()} className="h-11 rounded-full bg-[#1f5c4b] px-5 font-semibold text-white disabled:opacity-40">{t('common.send')}</button>
          </form>
        </div>
      </div>
      {reply.error && <div className="mt-3"><ErrorNote>{describeError(reply.error)}</ErrorNote></div>}
      {followUp.status === 'active' && (
        <button type="button" className="mt-3 w-full text-center text-sm text-ink-soft underline underline-offset-4 dark:text-paper-300"
          onClick={() => {
            const reason = window.prompt(t('followup.stopPrompt'));
            if (reason) stop.mutate({ followUpId: followUp.id, reason });
          }}>
          {t('followup.stopFollowUp')}
        </button>
      )}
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
      {message && <p className="mt-1.5 whitespace-pre-line" lang={message.language} dir={isRTL(message.language) ? 'rtl' : 'ltr'}>{message.text}</p>}
    </details>
  );
}

function TaskBoard({ tasks, followUps }: { tasks: CommunityTask[]; followUps: FollowUp[] }) {
  const { t, dangerSign, describeError } = useI18n();
  const event = useTaskEvent();
  const closed = tasks.filter((item) => item.status === 'closed');
  return (
    <section aria-label={t('followup.ashaTasks')} className="min-w-0">
      <h2 className="mb-3 flex items-center gap-2 font-display text-3xl text-plum-900 dark:text-paper-50"><Users /> {t('followup.ashaTasks')}</h2>
      {event.error && <div className="mb-3"><ErrorNote>{describeError(event.error)}</ErrorNote></div>}
      <div className="grid grid-cols-1 gap-3 lg:grid-cols-3 xl:grid-cols-1 2xl:grid-cols-3">
        {COLUMNS.map((col) => {
          const items = tasks.filter((item) => col.status.includes(item.status)).sort((a, b) => (a.priority === 'urgent' ? -1 : 1) - (b.priority === 'urgent' ? -1 : 1));
          return (
            <div key={col.titleKey} className="rounded-[22px] bg-plum-900/[0.04] p-3 dark:bg-white/5">
              <p className="mb-2 px-1 text-sm font-semibold text-ink-soft dark:text-paper-300">{t(col.titleKey)} · {items.length}</p>
              <div className="space-y-2">
                {items.length === 0 && <p className="px-1 py-3 text-xs text-ink-soft dark:text-paper-400">{t('followup.nothingHere')}</p>}
                {items.map((item) => (
                  <article key={item.id} className="rounded-2xl bg-white p-3.5 shadow-sm dark:bg-plum-900">
                    <div className="flex items-center justify-between gap-2">
                      <Badge tone={item.priority === 'urgent' ? 'alert' : 'pending'}>{item.priority === 'urgent' ? t('followup.urgent') : t('followup.routine')}</Badge>
                      <span className="font-mono text-[11px] text-ink-soft dark:text-paper-400" dir="ltr">{clock(item.createdAt)}</span>
                    </div>
                    <p className="mt-2 font-semibold">{item.motherName}</p>
                    <p className="text-sm text-ink-soft dark:text-paper-300">
                      {item.kind === 'danger_sign' ? item.dangerSigns.map((d) => dangerSign(d)).join('; ')
                        : item.kind === 'unreachable' ? t('followup.unreachableVisit') : t('followup.unclearVisit')}
                    </p>
                    {item.asha && <p className="mt-1 text-xs text-ink-soft dark:text-paper-400">{t('followup.ashaPrefix', { name: item.asha.name })}{item.asha.village ? ` · ${item.asha.village}` : ''}</p>}
                    <AshaMessage task={item} message={ashaMessage(followUps, item)} />
                    <div className="mt-3 flex flex-wrap gap-1.5">
                      {item.status === 'open' && <Button size="sm" variant="plum" onClick={() => event.mutate({ task: item, type: 'acknowledge' })}>{t('common.acknowledge')}</Button>}
                      {(item.status === 'open' || item.status === 'acknowledged') && (
                        <>
                          <Button size="sm" variant="outline" onClick={() => event.mutate({ task: item, type: 'visited' })}>{t('followup.visited')}</Button>
                          <Button size="sm" variant="danger" onClick={() => event.mutate({ task: item, type: 'referred' })}>{t('followup.referred')}</Button>
                        </>
                      )}
                      <Button size="sm" variant="ghost" onClick={() => {
                        const note = window.prompt(t('followup.whatWasDone'));
                        if (note) event.mutate({ task: item, type: 'close', note });
                      }}>{t('common.close')}</Button>
                    </div>
                  </article>
                ))}
              </div>
            </div>
          );
        })}
      </div>
      {closed.length > 0 && (
        <details className="mt-3 rounded-2xl bg-plum-900/[0.04] p-3 text-sm dark:bg-white/5">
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
    </section>
  );
}
