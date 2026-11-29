import clsx from 'clsx';
import { useQuery } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { AlertTriangle, Bed, Pause, Printer, RotateCcw, Search, Speaker, X } from '../components/icons';
import { Badge, Button, Empty, ErrorNote } from '../components/ui';
import { useI18n } from '../i18n';
import { get, post } from '../lib/api';
import { clock, day, isRTL, LOCALES, localizeName } from '../lib/format';
import { useWard } from '../lib/queries';
import type { Locale } from '../lib/types';
import { pauseSpeaking, restartSpeaking, resumeSpeaking, speak, stopSpeaking } from '../lib/voice';
import { usePrefs } from './prefs';

interface Speech {
  asOf: string;
  wardRevision: number;
  chunks: { bed: number; encounterId: string; text: string }[];
}

export function HandoverPage() {
  const { language, setLanguage } = usePrefs();
  const { t, stage, describeError } = useI18n();
  const [acked, setAcked] = useState<{ ok: boolean; error?: string } | null>(null);
  const [audio, setAudio] = useState<{ id: string; paused: boolean } | null>(null);
  const [query, setQuery] = useState('');
  const ward = useWard();
  const speech = useQuery({
    queryKey: ['handover-speech', language],
    queryFn: ({ signal }) => get<Speech>(`/handover/speech?language=${language}`, signal),
    refetchInterval: 15_000,
  });

  useEffect(() => {
    document.title = t('handover.docTitle');
  }, [t]);

  useEffect(() => stopSpeaking, []);

  function startFresh(id: string, text: string) {
    if (!text.trim()) return;
    setAudio({ id, paused: false });
    void speak({
      text,
      language,
      onEnd: () => setAudio((cur) => (cur?.id === id ? null : cur)),
    });
  }

  function handlePlayPause(id: string, text: string) {
    if (audio?.id === id) {
      if (!audio.paused) {
        pauseSpeaking();
        setAudio({ id, paused: true });
      } else {
        setAudio({ id, paused: false });
        if (!resumeSpeaking()) startFresh(id, text);
      }
      return;
    }
    startFresh(id, text);
  }

  function handleRestart(id: string, text: string) {
    if (audio?.id === id) {
      setAudio({ id, paused: false });
      if (restartSpeaking()) return;
    }
    startFresh(id, text);
  }

  const chunks = speech.data?.chunks ?? [];
  const trimmed = query.trim().toLowerCase();
  const filtered = chunks.filter((c) => {
    if (!trimmed) return true;
    const bedInfo = ward.data?.beds.find((b) => b.bed === c.bed);
    const rawName = bedInfo?.encounter?.name ?? '';
    const displayName = rawName ? localizeName(rawName, language) : '';
    const bedLabel = t('common.bed', { n: c.bed });
    return (
      String(c.bed).includes(trimmed) ||
      `bed ${c.bed}`.includes(trimmed) ||
      bedLabel.toLowerCase().includes(trimmed) ||
      rawName.toLowerCase().includes(trimmed) ||
      displayName.toLowerCase().includes(trimmed) ||
      c.text.toLowerCase().includes(trimmed)
    );
  });

  const allText = filtered.map((c) => c.text).join(' ');
  const allPlaying = audio?.id === 'all' && !audio.paused;
  const allPaused = audio?.id === 'all' && audio.paused;

  return (
    <div className="mx-auto max-w-4xl p-4 sm:p-6">
      <header className="mb-5 flex flex-wrap items-end justify-between gap-4">
        <div>
          <p className="eyebrow text-plum-500 dark:text-marigold-300">{t('handover.eyebrow')}</p>
          <h1 className="font-display text-5xl leading-none text-plum-900 dark:text-paper-50">{t('handover.heading')}</h1>
          {speech.data && <p className="mt-2 text-ink-soft dark:text-paper-300">{t('handover.asOfRev', { day: day(speech.data.asOf), time: clock(speech.data.asOf), rev: speech.data.wardRevision })}</p>}
        </div>
        <div className="no-print flex flex-wrap items-center gap-2">
          <label className="sr-only" htmlFor="handover-language">{t('handover.languageLabel')}</label>
          <select id="handover-language" value={language} onChange={(e) => { stopSpeaking(); setAudio(null); setLanguage(e.target.value as Locale); }}
            className="h-11 rounded-full border border-plum-900/15 bg-white px-4 dark:border-white/15 dark:bg-plum-900">
            {LOCALES.map((l) => <option key={l.locale} value={l.locale}>{l.native}</option>)}
          </select>
          <Button variant={allPlaying ? 'danger' : allPaused ? 'plum' : 'primary'} onClick={() => handlePlayPause('all', allText)} aria-pressed={audio?.id === 'all'} disabled={filtered.length === 0}>
            {allPlaying ? <Pause size={18} /> : <Speaker size={18} />}
            {allPlaying ? t('handover.clickToPause') : allPaused ? t('handover.resume') : t('handover.readAloud')}
          </Button>
          <Button variant="outline" onClick={() => handleRestart('all', allText)} title={t('handover.restart')} aria-label={t('handover.restart')} disabled={filtered.length === 0} className="dark:text-paper-50">
            <RotateCcw size={17} />
          </Button>
          <Button variant="outline" onClick={() => window.print()} className="dark:text-paper-50"><Printer size={18} /> {t('common.print')}</Button>
        </div>
      </header>

      {chunks.length > 0 && (
        <div className="no-print relative mb-4">
          <label className="sr-only" htmlFor="handover-search">{t('handover.searchPlaceholder')}</label>
          <Search size={18} className="pointer-events-none absolute start-4 top-1/2 -translate-y-1/2 text-ink-soft dark:text-paper-400" />
          <input
            id="handover-search"
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={t('handover.searchPlaceholder')}
            dir={isRTL(language) ? 'rtl' : 'ltr'}
            lang={language}
            className="h-12 w-full rounded-2xl border border-plum-900/15 bg-white pe-24 ps-11 text-base text-ink shadow-xs placeholder:text-ink-soft/70 focus:border-plum-600 focus:outline-none dark:border-white/15 dark:bg-plum-900 dark:text-paper-50 dark:placeholder:text-paper-400"
          />
          {trimmed && (
            <div className="absolute end-3 top-1/2 flex -translate-y-1/2 items-center gap-1.5">
              <span className="rounded-full bg-plum-900/[0.06] px-2 py-0.5 font-mono text-xs font-semibold text-plum-800 dark:bg-white/10 dark:text-paper-200">
                {filtered.length}/{chunks.length}
              </span>
              <button
                type="button"
                onClick={() => setQuery('')}
                aria-label={t('common.close')}
                className="grid size-7 place-items-center rounded-full text-ink-soft hover:bg-plum-900/8 dark:text-paper-300 dark:hover:bg-white/10"
              >
                <X size={15} />
              </button>
            </div>
          )}
        </div>
      )}

      {speech.error && <ErrorNote>{describeError(speech.error)}</ErrorNote>}

      {trimmed && filtered.length === 0 ? (
        <Empty>{t('handover.noMatches', { query: query.trim() })}</Empty>
      ) : (
        <ol className="space-y-4" dir={isRTL(language) ? 'rtl' : 'ltr'} lang={language}>
          {filtered.map((c) => {
            const chunkId = `${c.encounterId}-${c.bed}`;
            const playing = audio?.id === chunkId && !audio.paused;
            const paused = audio?.id === chunkId && audio.paused;
            const bedInfo = ward.data?.beds.find((b) => b.bed === c.bed);
            const rawName = bedInfo?.encounter?.name ?? '';
            const displayName = rawName ? localizeName(rawName, language) : '';
            const openAlerts = (bedInfo?.alerts ?? []).filter((a) => a.current && a.status !== 'resolved' && a.status !== 'invalidated').length;
            const stageLabel = bedInfo?.encounter ? stage(bedInfo.encounter.stage) : '';
            return (
              <li
                key={chunkId}
                className={clsx(
                  'overflow-hidden rounded-[22px] border bg-white shadow-sm dark:bg-plum-900',
                  openAlerts > 0 ? 'border-alert/40' : 'border-plum-900/10 dark:border-white/10',
                )}
              >
                <div
                  className={clsx(
                    'flex flex-wrap items-center justify-between gap-3 border-b px-5 py-3.5',
                    openAlerts > 0
                      ? 'border-alert/20 bg-alert-soft/55 dark:border-alert/30 dark:bg-alert/15'
                      : 'border-plum-900/8 bg-plum-900/[0.03] dark:border-white/10 dark:bg-white/[0.04]',
                  )}
                >
                  <div className="flex min-w-0 flex-wrap items-center gap-2.5">
                    <span className="inline-flex shrink-0 items-center gap-1.5 rounded-full bg-plum-800 px-3 py-1 font-mono text-xs font-bold uppercase tracking-wider text-marigold-300 dark:bg-marigold-400 dark:text-plum-950">
                      <Bed size={14} />
                      {t('common.bed', { n: c.bed })}
                    </span>
                    {displayName && (
                      <h2 className="font-display text-2xl font-semibold leading-none text-plum-900 dark:text-paper-50 sm:text-[1.75rem]">
                        {displayName}
                      </h2>
                    )}
                    {stageLabel && <Badge tone="neutral" icon={false}>{stageLabel}</Badge>}
                    {openAlerts > 0 && (
                      <Badge tone="alert" icon={false}>
                        <AlertTriangle size={12} />
                        {openAlerts > 1 ? t('ward.alertMany', { n: openAlerts }) : t('ward.alertOne', { n: openAlerts })}
                      </Badge>
                    )}
                  </div>
                  <div className="no-print flex shrink-0 flex-col items-end gap-1">
                    <div className="flex items-center gap-1.5">
                      <button type="button" onClick={() => handlePlayPause(chunkId, c.text)} aria-pressed={playing}
                        aria-label={playing ? t('handover.clickToPause') : paused ? t('handover.resume') : t('handover.readBedAria', { bed: c.bed })}
                        title={playing ? t('handover.clickToPause') : paused ? t('handover.resume') : t('handover.readBedAria', { bed: c.bed })}
                        className={clsx('grid size-10 place-items-center rounded-full transition',
                          playing
                            ? 'animate-pulse-ring bg-alert text-white shadow-sm hover:brightness-110'
                            : paused
                              ? 'bg-marigold-500 text-plum-950 shadow-sm hover:bg-marigold-400'
                              : 'bg-plum-900/8 text-plum-900 hover:bg-plum-900/15 dark:bg-white/12 dark:text-paper-50 dark:hover:bg-white/20')}>
                        {playing ? <Pause size={17} /> : <Speaker size={17} />}
                      </button>
                      <button type="button" onClick={() => handleRestart(chunkId, c.text)}
                        aria-label={t('handover.restart')}
                        title={t('handover.restart')}
                        className="grid size-10 place-items-center rounded-full border border-plum-900/15 bg-white text-plum-800 transition hover:bg-plum-900/5 dark:border-white/15 dark:bg-white/5 dark:text-paper-200 dark:hover:bg-white/10">
                        <RotateCcw size={16} />
                      </button>
                    </div>
                    {(playing || paused) && (
                      <span className={clsx('max-w-[10rem] text-end text-[11px] font-semibold leading-tight', playing ? 'text-alert' : 'text-plum-700 dark:text-marigold-300')}>
                        {playing ? t('handover.clickToPause') : t('handover.resume')}
                      </span>
                    )}
                  </div>
                </div>
                <div className="clinical px-5 py-4">
                  <p className="leading-relaxed text-ink dark:text-paper-100">{c.text}</p>
                </div>
              </li>
            );
          })}
        </ol>
      )}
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
