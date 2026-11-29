import { useQuery } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { Printer, Speaker } from '../components/icons';
import { Button, ErrorNote } from '../components/ui';
import { useI18n } from '../i18n';
import { get, post } from '../lib/api';
import { clock, day, isRTL, LOCALES } from '../lib/format';
import type { Locale } from '../lib/types';
import { speak, stopSpeaking } from '../lib/voice';
import { usePrefs } from './prefs';

interface Speech {
  asOf: string;
  wardRevision: number;
  chunks: { bed: number; encounterId: string; text: string }[];
}

export function HandoverPage() {
  const { language, setLanguage } = usePrefs();
  const { t, describeError } = useI18n();
  const [acked, setAcked] = useState<{ ok: boolean; error?: string } | null>(null);
  const speech = useQuery({
    queryKey: ['handover-speech', language],
    queryFn: ({ signal }) => get<Speech>(`/handover/speech?language=${language}`, signal),
    refetchInterval: 15_000,
  });

  useEffect(() => {
    document.title = t('handover.docTitle');
  }, [t]);

  useEffect(() => stopSpeaking, []);

  async function readAll() {
    const text = speech.data?.chunks.map((c) => c.text).join(' ') ?? '';
    await speak({ text, language });
  }

  return (
    <div className="mx-auto max-w-4xl p-4 sm:p-6">
      <header className="mb-6 flex flex-wrap items-end justify-between gap-4">
        <div>
          <p className="eyebrow text-plum-500 dark:text-marigold-300">{t('handover.eyebrow')}</p>
          <h1 className="font-display text-5xl leading-none text-plum-900 dark:text-paper-50">{t('handover.heading')}</h1>
          {speech.data && <p className="mt-2 text-ink-soft dark:text-paper-300">{t('handover.asOfRev', { day: day(speech.data.asOf), time: clock(speech.data.asOf), rev: speech.data.wardRevision })}</p>}
        </div>
        <div className="no-print flex flex-wrap items-center gap-2">
          <label className="sr-only" htmlFor="handover-language">{t('handover.languageLabel')}</label>
          <select id="handover-language" value={language} onChange={(e) => setLanguage(e.target.value as Locale)}
            className="h-11 rounded-full border border-plum-900/15 bg-white px-4 dark:border-white/15 dark:bg-plum-900">
            {LOCALES.map((l) => <option key={l.locale} value={l.locale}>{l.native}</option>)}
          </select>
          <Button variant="primary" onClick={readAll}><Speaker size={18} /> {t('handover.readAloud')}</Button>
          <Button variant="outline" onClick={() => window.print()} className="dark:text-paper-50"><Printer size={18} /> {t('common.print')}</Button>
        </div>
      </header>
      {speech.error && <ErrorNote>{describeError(speech.error)}</ErrorNote>}
      <ol className="space-y-3" dir={isRTL(language) ? 'rtl' : 'ltr'} lang={language}>
        {speech.data?.chunks.map((c) => (
          <li key={c.encounterId + c.bed} className="clinical rounded-[22px] bg-white p-5 shadow-sm dark:bg-plum-900">
            <div className="flex items-start justify-between gap-4">
              <p className="leading-relaxed">{c.text}</p>
              <button type="button" onClick={() => void speak({ text: c.text, language })} aria-label={t('handover.readBedAria', { bed: c.bed })}
                className="no-print grid size-11 shrink-0 place-items-center rounded-full bg-plum-900/5 hover:bg-plum-900/10 dark:bg-white/10"><Speaker size={18} /></button>
            </div>
          </li>
        ))}
      </ol>
      {speech.data && (
        <div className="no-print mt-6 rounded-[22px] bg-plum-900/[0.04] p-5 dark:bg-white/5">
          <p className="font-semibold">{t('handover.ackTitle')}</p>
          <p className="text-sm text-ink-soft dark:text-paper-300">{t('handover.ackDesc')}</p>
          {acked ? <p className={acked.ok ? 'mt-3 font-semibold text-ok' : 'mt-3 font-semibold text-alert'} role="status">{acked.ok ? t('handover.acked') : acked.error}</p> : (
            <form className="mt-3 flex flex-wrap gap-2" onSubmit={async (e) => {
              e.preventDefault();
              const f = new FormData(e.currentTarget);
              try {
                await post('/handover/acknowledgements', { wardRevision: speech.data!.wardRevision, outgoing: f.get('outgoing'), incoming: f.get('incoming') });
                setAcked({ ok: true });
              } catch (err) {
                setAcked({ ok: false, error: describeError(err) });
              }
            }}>
              <input name="outgoing" required placeholder={t('handover.outgoingNurse')} className="h-11 rounded-full border border-plum-900/15 bg-white px-4 dark:bg-plum-900" />
              <input name="incoming" required placeholder={t('handover.incomingNurse')} className="h-11 rounded-full border border-plum-900/15 bg-white px-4 dark:bg-plum-900" />
              <Button type="submit">{t('common.acknowledge')}</Button>
            </form>
          )}
        </div>
      )}
    </div>
  );
}
