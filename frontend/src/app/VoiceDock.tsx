import clsx from 'clsx';
import { useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router';
import { AlertTriangle, Check, Clock, Mic, MicOff, Sparkle, Speaker, X } from '../components/icons';
import { setVoiceGlow } from '../components/SiriEdgeGlow';
import { Badge, Button, ErrorNote } from '../components/ui';
import { useI18n, type I18n, type I18nKey } from '../i18n';
import { isRTL, pick } from '../lib/format';
import { ApiError } from '../lib/api';
import { useAddNote, useInterpret, useLanguages, useProposalAction, useProviders, useSettings } from '../lib/queries';
import type { InterpretResult, Locale, Messages, Proposal, ReadbackLine } from '../lib/types';
import { browserRecognitionAvailable, recordClip, speak, startBrowserRecognition, startServerStream, transcribeFlow, type Capture, type ClipRecorder } from '../lib/voice';
import { usePrefs } from './prefs';
import { QuickEntry } from './QuickEntry';
import { FLOW_PROVIDER, FlowHelp, trackInsertion, type Burst } from './WisprFlow';

const CLARIFY_KEYS: Record<string, I18nKey> = {
  BED_REQUIRED: 'voice.clarify.BED_REQUIRED',
  READING_REQUIRED: 'voice.clarify.READING_REQUIRED',
  BED_VALUE_COUNT: 'voice.clarify.BED_VALUE_COUNT',
  UNRESOLVED_MEASUREMENT: 'voice.clarify.UNRESOLVED_MEASUREMENT',
  OBSERVATION_REQUIRED: 'voice.clarify.OBSERVATION_REQUIRED',
  UNRESOLVED_TIME: 'voice.clarify.UNRESOLVED_TIME',
  REPEAT_COMMAND: 'voice.clarify.REPEAT_COMMAND',
};

/** Wait after Flow stops typing before sending what it typed. */
const FLOW_SEND_DELAY_MS = 900;
/** Holding the mic at least this long acts as push-to-talk; shorter taps toggle. */
const HOLD_MIC_MS = 450;
const MODIFIER_KEYS = new Set(['Control', 'Meta', 'Alt', 'Shift', 'OS', 'Fn', 'FnLock', 'Hyper', 'Super', 'AltGraph']);

type SourceKind = 'typed' | 'speech' | 'dictation';

type Pending = { proposal: Proposal; readback: ReadbackLine[] };

export function VoiceDock({ onBed, featured = false }: { onBed?: (bed: number) => void; featured?: boolean }) {
  const { language, sessionId, flow, setFlow } = usePrefs();
  const i18n = useI18n();
  const { t, describeError } = i18n;
  const providers = useProviders();
  const settings = useSettings();
  const languages = useLanguages();
  const support = languages.data?.find((l) => l.locale === language);
  const interpret = useInterpret();
  const action = useProposalAction();
  const [text, setText] = useState('');
  const [partial, setPartial] = useState('');
  const [pending, setPending] = useState<Pending | null>(null);
  const [answer, setAnswer] = useState<{ labelKey: I18nKey; text?: string; textKey?: I18nKey; urgent?: boolean } | null>(null);
  // A remark about a mother the assistant offers to save as a note.
  const [note, setNote] = useState<{ encounterId: string; name: string; bed: number; text: string; language: string; source: 'typed' | 'dictated' } | null>(null);
  const addNote = useAddNote();
  const lastKind = useRef<SourceKind>('typed');
  const navigate = useNavigate();
  const [clarifyKey, setClarifyKey] = useState<I18nKey | null>(null);
  // Words for the clarify prompt ({bed}), and whether the bed is what is
  // missing: only then are bed buttons offered.
  const [clarifyParams, setClarifyParams] = useState<Record<string, string | number>>({});
  const [askBed, setAskBed] = useState(false);
  const lastSaid = useRef('');
  const [savedKey, setSavedKey] = useState<I18nKey | null>(null);
  const [savedParams, setSavedParams] = useState<Record<string, string | number>>({});
  const [error, setError] = useState<string | null>(null);
  const [listening, setListening] = useState(false);
  const [level, setLevel] = useState(0);
  const [verified, setVerified] = useState(false);
  const [flowSending, setFlowSending] = useState(false);
  const capture = useRef<Capture | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const outcomeRef = useRef<HTMLDivElement>(null);
  // What Wispr Flow typed: the burst being tracked, whether the box holds
  // dictated text, and the timer that sends it once Flow stops typing.
  const burst = useRef<Burst | null>(null);
  const dictated = useRef(false);
  // Set when the nurse edits by hand: she sends with Enter, not the timer.
  const editing = useRef(false);
  const flowTimer = useRef<number | undefined>(undefined);
  // Speech callbacks outlive renders, so they read the pending proposal here.
  const pendingRef = useRef<Pending | null>(null);
  useEffect(() => {
    pendingRef.current = pending;
  }, [pending]);

  // The ward recognises speech only with a speech-to-text engine; a voice
  // (text-to-speech) engine alone cannot hear the nurse.
  const sttEngine = providers.data?.status.providers?.find((p) => p.capability === 'stt' && p.breaker !== 'open');
  const serverVoice = !!sttEngine;
  // Read back with the ward's speech engine when it has one; otherwise the
  // browser's voice, without a request that can only fail.
  const serverSpeech = providers.data?.status.providers?.some((p) => p.capability === 'tts' && p.breaker !== 'open') ?? false;
  const browserVoice = browserRecognitionAvailable();

  const reset = () => {
    setAnswer(null);
    setNote(null);
    setClarifyKey(null);
    setSavedKey(null);
    setError(null);
  };

  async function readBackAndArm(p: Pending) {
    const line = p.readback.map((l) => l.text).join(' ');
    const request = { proposalId: p.proposal.id, sessionId: p.proposal.sessionId, version: p.proposal.version, bed: p.proposal.entries[0]?.bed ?? 0 };
    await speak({ request, text: line, language, server: serverSpeech });
    try {
      const armed = await action.mutateAsync({ action: 'arm', proposal: p.proposal });
      setPending({ ...p, proposal: armed.proposal });
    } catch (e) {
      setError(describeError(e));
    }
  }

  function handleResult(result: InterpretResult) {
    if ('proposal' in result && result.intent !== 'confirm' && result.intent !== 'cancel' && 'readback' in result) {
      const readback = result.readback as Partial<Record<string, ReadbackLine[]>>;
      const lines = readback[language] ?? readback['en-IN'] ?? [];
      const p = { proposal: result.proposal as Proposal, readback: lines };
      setPending(p);
      setVerified(false);
      const bed = p.proposal.entries[0]?.bed;
      if (bed) onBed?.(bed);
      void readBackAndArm(p);
      return;
    }
    if (result.intent === 'confirm' && 'proposal' in result) {
      setPending(null);
      setSavedKey('voice.savedTimestamped');
      return;
    }
    if (result.intent === 'cancel') {
      setPending(null);
      setSavedKey('voice.cancelledNothingSaved');
      return;
    }
    if ('answer' in result && result.answer) {
      const said = pick(result.answer as Messages, language);
      setAnswer({ labelKey: 'voice.answerChart', text: said });
      void speak({ text: said, language, server: serverSpeech });
      return;
    }
    if (result.intent === 'handover') {
      setAnswer({ labelKey: 'voice.handoverLabel', textKey: 'voice.openingHandover' });
      void navigate('/app/handover');
      return;
    }
    if (result.intent === 'phrase' && 'texts' in result) {
      // A phrasebook line for the mother ("please drink some water").
      const said = pick(result.texts as Messages, language);
      setAnswer({ labelKey: 'voice.phraseMother', text: said });
      // Spoken for the mother in the selected language, by the ward's voice.
      const phrase = (result as { phrase?: string }).phrase;
      void speak({ ...(phrase ? { request: { phrase } } : {}), text: said, language, server: serverSpeech });
      return;
    }
    if (result.intent === 'assistant') {
      // Not a chart command: the assistant answers what she said, and
      // offers a remark about a mother as a note on her chart.
      const r = result as { kind?: string; reply?: string; urgent?: boolean; bed?: number; name?: string; encounterId?: string; said?: string; language?: string };
      const said = r.reply ?? (r.kind === 'note' && r.name ? t('voice.noteOffer', { name: r.name, bed: r.bed ?? '' }) : t('voice.notOnChart'));
      setAnswer({ labelKey: r.urgent ? 'voice.assistantUrgent' : 'voice.assistantLabel', text: said, urgent: !!r.urgent });
      if (r.kind === 'note' && r.encounterId && r.name && r.bed) {
        setNote({ encounterId: r.encounterId, name: r.name, bed: r.bed, text: r.said ?? lastSaid.current,
          language: r.language ?? language, source: lastKind.current === 'typed' ? 'typed' : 'dictated' });
      }
      void speak({ text: said, language: (r.language as Locale | undefined) ?? language, server: serverSpeech });
      return;
    }
    if (result.intent === 'clarify') {
      // Asked aloud as well as shown, in the selected language: the nurse's
      // eyes and hands are on the mother.
      const r = result as { code?: string; bed?: number; emptyBed?: number };
      let key = CLARIFY_KEYS[String(r.code)] ?? 'voice.repeatBedFirst';
      const params: Record<string, string | number> = {};
      if (r.emptyBed) {
        key = 'voice.clarify.BED_EMPTY';
        params.bed = r.emptyBed;
      } else if (r.bed) params.bed = r.bed;
      setClarifyKey(key);
      setClarifyParams(params);
      setAskBed(r.code === 'BED_REQUIRED' || r.code === 'BED_VALUE_COUNT');
      void speak({ text: t(key, params), language, server: serverSpeech });
      return;
    }
    setClarifyKey('voice.notOnChart');
    void speak({ text: t('voice.notOnChart'), language, server: serverSpeech });
  }

  function stopFlowTimer() {
    window.clearTimeout(flowTimer.current);
    flowTimer.current = undefined;
    setFlowSending(false);
  }

  async function submit(transcript: string, kind: SourceKind = 'typed') {
    const trimmed = transcript.trim();
    stopFlowTimer();
    dictated.current = false;
    editing.current = false;
    burst.current = null;
    if (!trimmed) return;
    lastSaid.current = trimmed.replace(/^Bed \d+, /, '');
    lastKind.current = kind;
    reset();
    const p = pendingRef.current;
    try {
      // Typed or dictated text: detect the language from what was written (a
      // Tamil nurse may still type Hinglish, Flow may write Hinglish), falling
      // back to hers. Speech: the browser recogniser listened in her language.
      const result = await interpret.mutateAsync({
        transcript: trimmed, sessionId, kind,
        ...(kind === 'dictation' ? { provider: FLOW_PROVIDER } : {}),
        ...(kind === 'speech' ? { language } : { language: 'auto' as const, fallbackLanguage: language }),
        ...(p?.proposal.armed ? { proposalId: p.proposal.id, proposalVersion: p.proposal.version } : {}),
      });
      handleResult(result);
      setText('');
    } catch (e) {
      const code = e instanceof ApiError ? e.code : '';
      if (p && (code === 'PROPOSAL_EXPIRED' || code === 'RECHECK_REQUIRED')) {
        // Said aloud, like every other prompt: an expired read-back is
        // cleared (nothing was saved); an unusual value waits for the tick.
        const key: I18nKey = code === 'PROPOSAL_EXPIRED' ? 'voice.readbackExpired' : 'voice.recheckFirst';
        if (code === 'PROPOSAL_EXPIRED') setPending(null);
        setText('');
        setClarifyKey(key);
        setClarifyParams({});
        setAskBed(false);
        void speak({ text: t(key), language, server: serverSpeech });
      } else {
        setError(describeError(e));
      }
    }
    // Keep the box focused so Flow types the next command (or "haan") into it.
    if (flow) inputRef.current?.focus({ preventScroll: true }); // the read-back stays in view
  }

  function onCommandChange(e: React.ChangeEvent<HTMLInputElement>) {
    const next = e.target.value;
    const inserted = next.length - text.length;
    setText(next);
    if (!next.trim()) {
      dictated.current = false;
      stopFlowTimer();
      return;
    }
    if (!flow) return;
    const native = e.nativeEvent as InputEvent;
    const seen = trackInsertion(burst.current, native.inputType ?? '', inserted, performance.now());
    burst.current = seen.burst;
    if (seen.dictated) {
      dictated.current = true;
      editing.current = false; // Flow inserted again after a hand edit
    }
    if (dictated.current && !editing.current) {
      // Send once Flow has finished typing; a key pressed by hand cancels.
      window.clearTimeout(flowTimer.current);
      setFlowSending(true);
      flowTimer.current = window.setTimeout(() => void submit(next, 'dictation'), FLOW_SEND_DELAY_MS);
    }
  }

  function onCommandKeyDown(e: React.KeyboardEvent<HTMLInputElement>) {
    // Flow's own shortcut (Ctrl + Win, Fn) and its paste are not the nurse editing.
    if (MODIFIER_KEYS.has(e.key) || e.ctrlKey || e.metaKey || e.key === 'Enter') return;
    editing.current = true;
    if (flowTimer.current !== undefined) stopFlowTimer();
  }

  async function saveNote() {
    if (!note) return;
    try {
      const { encounterId, text, language: lang, source } = note;
      await addNote.mutateAsync({ encounterId, text, language: lang, kind: 'progress', source });
      setNote(null);
      setSavedKey('voice.noteSaved');
      setSavedParams({ name: note.name });
    } catch (e) {
      setError(describeError(e));
    }
  }

  async function confirm() {
    if (!pending) return;
    try {
      await action.mutateAsync({ action: 'confirm', proposal: pending.proposal, verifiedExceptions: verified });
      setPending(null);
      setSavedKey('voice.savedTimestamped');
    } catch (e) {
      setError(describeError(e));
    }
  }

  async function cancel() {
    if (!pending) return;
    try {
      await action.mutateAsync({ action: 'cancel', proposal: pending.proposal });
    } catch {
      /* already gone */
    }
    setPending(null);
    setSavedKey('voice.cancelledNothingSaved');
  }

  // Clip recording (Wispr Flow API or ward recogniser) + tap/hold mic support.
  const ptt = useRef<ClipRecorder | null>(null);
  const pttStarting = useRef(false);
  const pressDownAt = useRef<number | null>(null);
  const startedThisPress = useRef(false);
  // Like a dictation app: record until the mic is pressed again, transcribe
  // the whole clip once (Wispr Flow with a key, else the ward's recogniser),
  // type it into the box, then send. The live stream cut speech at every
  // pause and acted on the fragments.
  const useClipMode = Boolean(settings.data?.wisprConfigured || serverVoice);
  const [heard, setHeard] = useState<{ text: string; engine: string } | null>(null);

  async function startTalk() {
    if (ptt.current || pttStarting.current) return;
    pttStarting.current = true;
    reset();
    setHeard(null);
    try {
      ptt.current = await recordClip((l) => setLevel(l));
      setListening(true);
    } catch (e) {
      setError(e instanceof DOMException && e.name === 'NotAllowedError' ? t('voice.micRefused') : describeError(e));
    } finally {
      pttStarting.current = false;
    }
  }

  async function stopTalk() {
    const rec = ptt.current;
    ptt.current = null;
    setListening(false);
    setLevel(0);
    if (!rec) return;
    try {
      const clip = await rec.stop();
      if (clip.size < 44 + 16000 * 2 * 0.15) return; // under 0.15 s: an accidental brush
      setFlowSending(true);
      const heard = await transcribeFlow(clip, language);
      setHeard(heard.text ? { text: heard.text, engine: heard.engine === 'wispr-flow' ? 'Wispr Flow' : heard.engine } : null);
      if (heard.text) {
        setText(heard.text);
        await submit(heard.text, 'dictation');
      }
    } catch (e) {
      setError(describeError(e));
    } finally {
      setFlowSending(false);
    }
  }

  async function startMic() {
    if (useClipMode) {
      await startTalk();
      return;
    }
    reset();
    try {
      const onEvent = (e: Parameters<Parameters<typeof startServerStream>[0]['onEvent']>[0]) => {
        if (e.type === 'level') setLevel(e.value);
        if (e.type === 'partial') setPartial(e.text);
        if (e.type === 'final') {
          setPartial('');
          if (!serverVoice) void submit(e.text, 'speech');
          else setText(e.text);
        }
        if (e.type === 'interpretation') handleResult(e.result);
        if (e.type === 'error') setError(e.message);
        if (e.type === 'stopped') setListening(false);
      };
      capture.current = serverVoice
        ? await startServerStream({ language, sessionId, onEvent })
        : startBrowserRecognition({ language, onEvent });
      setListening(true);
    } catch (e) {
      setError(e instanceof DOMException && e.name === 'NotAllowedError' ? t('voice.micRefused') : describeError(e));
    }
  }

  async function stopMic() {
    if (ptt.current) {
      await stopTalk();
      return;
    }
    capture.current?.stop();
    capture.current = null;
    setListening(false);
    setLevel(0);
  }

  useEffect(() => {
    // Alt/Fn push-to-talk needs an engine to send the clip to; without one
    // the Wispr Flow desktop app types into the box instead.
    if (!useClipMode) return;
    const isTalkKey = (e: KeyboardEvent) => e.key === 'Alt' || e.key === 'Fn' || e.code === 'Fn';
    const down = (e: KeyboardEvent) => {
      if (!isTalkKey(e) || e.repeat) return;
      e.preventDefault();
      void startTalk();
    };
    const up = (e: KeyboardEvent) => {
      if (!isTalkKey(e)) return;
      e.preventDefault();
      void stopTalk();
    };
    window.addEventListener('keydown', down);
    window.addEventListener('keyup', up);
    return () => {
      window.removeEventListener('keydown', down);
      window.removeEventListener('keyup', up);
    };
  });

  const glowActive = listening || flowSending;
  useEffect(() => {
    setVoiceGlow(glowActive, level);
  }, [glowActive, level]);

  useEffect(() => () => {
    capture.current?.stop();
    ptt.current?.cancel();
    window.clearTimeout(flowTimer.current);
    setVoiceGlow(false, 0);
  }, []);

  // On a phone the read-back appears below the fold: bring it into view so
  // the nurse sees what she is confirming, moving the page as little as
  // possible.
  const outcomeKey = `${pending?.proposal.id ?? ''}${pending?.proposal.armed ? ':armed' : ''}|${clarifyKey ?? ''}|${answer?.text ?? answer?.textKey ?? ''}|${savedKey ?? ''}|${error ?? ''}`;
  useEffect(() => {
    if (outcomeKey === '||||') return;
    const reduce = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    // A long read-back can be taller than a phone screen: what must be
    // reachable is "Haan, save", so the buttons are brought into view.
    const target = outcomeRef.current?.querySelector('[data-outcome-actions]') ?? outcomeRef.current;
    if (!target) return;
    const show = (behavior: ScrollBehavior) => target.scrollIntoView({ block: 'nearest', behavior });
    show(reduce ? 'auto' : 'smooth');
    if (typeof ResizeObserver === 'undefined') return;
    // Opening the bed's chart above can push the panel down after this; keep
    // the buttons in view while the page settles, unless the nurse scrolls.
    const offScreen = () => {
      const r = target.getBoundingClientRect();
      return r.bottom > window.innerHeight || r.top < 0;
    };
    const watch = new ResizeObserver(() => {
      if (offScreen()) show('auto');
    });
    const stop = () => {
      watch.disconnect();
      window.clearTimeout(timer);
      window.removeEventListener('wheel', stop);
      window.removeEventListener('touchmove', stop);
    };
    const timer = window.setTimeout(stop, 2000);
    watch.observe(document.body);
    window.addEventListener('wheel', stop, { passive: true });
    window.addEventListener('touchmove', stop, { passive: true });
    return stop;
  }, [outcomeKey]);

  const canMic = useClipMode || serverVoice || browserVoice;
  const requiresRepeat = pending?.proposal.entries.some((e) => e.requiresRepeat || e.readings?.some((r) => r.requiresRepeat));

  const micHandlers = {
    disabled: !canMic,
    onPointerDown: (e: React.PointerEvent<HTMLButtonElement>) => {
      if (e.pointerType === 'mouse' && e.button !== 0) return;
      e.preventDefault();
      try {
        e.currentTarget.setPointerCapture(e.pointerId);
      } catch {
        /* synthetic or unsupported pointer */
      }
      if (listening) {
        startedThisPress.current = false;
        pressDownAt.current = null;
        void stopMic();
      } else {
        startedThisPress.current = true;
        pressDownAt.current = performance.now();
        void startMic();
      }
    },
    onPointerUp: () => {
      if (!startedThisPress.current || pressDownAt.current === null) return;
      const heldMs = performance.now() - pressDownAt.current;
      pressDownAt.current = null;
      startedThisPress.current = false;
      if (heldMs >= HOLD_MIC_MS) {
        void stopMic();
      }
    },
    onPointerCancel: () => {
      pressDownAt.current = null;
      startedThisPress.current = false;
    },
    onClick: (e: React.MouseEvent<HTMLButtonElement>) => {
      // Pointer taps are handled in pointerDown/Up; keyboard Enter/Space has detail === 0.
      if (e.detail !== 0) return;
      if (listening) void stopMic();
      else void startMic();
    },
    'aria-pressed': listening,
    'aria-label': listening ? t('voice.stopListening') : t('voice.startListening'),
  };

  const hasOutcome = Boolean(error || clarifyKey || answer || savedKey || pending);

  return (
    <div className={clsx('rounded-[24px] transition-all duration-300', featured && 'flex flex-1 flex-col', glowActive && 'siri-dock-frame shadow-[0_0_40px_-8px_rgb(188_130_243/0.6)]')}>
      <section
        aria-label={t('voice.title')}
        className={clsx(
          'clinical relative flex min-w-0 flex-1 flex-col justify-between overflow-hidden rounded-[22px] bg-plum-900 p-5 text-paper-50 shadow-[0_24px_60px_-36px_rgb(23_7_18/0.85)]',
        )}
      >
        {/* Subtle warm ambient depth inside the voice panel */}
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_at_50%_0%,rgb(242_184_79/0.12),transparent_60%),radial-gradient(ellipse_at_85%_100%,rgb(165_98_138/0.16),transparent_55%)]"
        />

        <div className="relative flex flex-1 flex-col justify-between gap-4">
          {featured ? (
            <>
              <div className="text-center">
                <p className="eyebrow text-marigold-300">{t('voice.title')}</p>
                <p className={clsx('mx-auto mt-1.5 max-w-[28ch] text-xs leading-relaxed', listening ? 'font-semibold text-marigold-300' : 'text-paper-200')}>
                  {listening ? t('voice.micListeningHint') : t('voice.micInstruction')}
                </p>
              </div>

              {!hasOutcome && (
                <div className="my-auto flex flex-col items-center justify-center py-4">
                  <div className="relative grid place-items-center">
                    {/* Ambient concentric ring when idle, swirling Apple Intelligence aura when active */}
                    <span
                      aria-hidden="true"
                      className={clsx(
                        'pointer-events-none absolute rounded-full transition-all duration-300',
                        glowActive
                          ? 'siri-orb-halo -inset-2.5 opacity-95 blur-md'
                          : 'size-28 border border-white/10 bg-white/[0.02]',
                      )}
                    />
                    {!glowActive && (
                      <span
                        aria-hidden="true"
                        className="pointer-events-none absolute size-36 rounded-full border border-white/[0.05]"
                      />
                    )}
                    <button
                      type="button"
                      {...micHandlers}
                      className={clsx(
                        'relative grid size-[76px] place-items-center rounded-full transition duration-200 disabled:cursor-not-allowed disabled:opacity-40',
                        listening
                          ? 'bg-plum-950 text-paper-50 shadow-[0_0_24px_rgb(188_130_243/0.65)] ring-2 ring-white/80'
                          : 'bg-marigold-400 text-plum-950 shadow-[0_14px_34px_-10px_rgb(229_154_38/0.7)] hover:scale-[1.03] hover:bg-marigold-300',
                      )}
                    >
                      {listening ? <Mic size={30} /> : canMic ? <Mic size={30} /> : <MicOff size={30} />}
                    </button>
                  </div>

                  {listening && (
                    <div className="mt-5 flex max-w-full items-center gap-3 rounded-full border border-white/15 bg-white/8 px-4 py-1.5 text-xs" role="status">
                      <span className="flex h-4 items-end gap-1" aria-hidden="true">
                        {[0.5, 0.8, 1, 0.7, 0.9].map((k, i) => (
                          <span key={i} className="w-1 rounded-full bg-marigold-300 transition-[height]" style={{ height: `${Math.max(4, Math.min(16, level * 46 * k + 4))}px` }} />
                        ))}
                      </span>
                      <span className="truncate text-paper-100">{partial ? <>{t('voice.hearing')} <em>{partial}</em></> : t('voice.listeningPrompt')}</span>
                    </div>
                  )}
                </div>
              )}

              {hasOutcome && (
                <div className="flex items-center justify-center">
                  <div className="relative grid place-items-center">
                    {glowActive && <span aria-hidden="true" className="siri-orb-halo pointer-events-none absolute -inset-1.5 rounded-full opacity-90 blur-sm" />}
                    <button
                      type="button"
                      {...micHandlers}
                      className={clsx(
                        'relative grid size-14 shrink-0 place-items-center rounded-full transition disabled:cursor-not-allowed disabled:opacity-40',
                        listening ? 'bg-plum-950 text-paper-50 ring-2 ring-white/80' : 'bg-marigold-400 text-plum-950 hover:bg-marigold-300',
                      )}
                    >
                      {listening ? <Mic size={24} /> : canMic ? <Mic size={24} /> : <MicOff size={24} />}
                    </button>
                  </div>
                </div>
              )}
            </>
          ) : (
            <div className="flex items-center justify-between gap-3">
              <div className="min-w-0">
                <p className="eyebrow text-marigold-300">{t('voice.title')}</p>
                <p className={clsx('mt-1 text-xs leading-relaxed', listening ? 'font-semibold text-marigold-300' : 'text-paper-200')}>
                  {listening ? t('voice.micListeningHint') : t('voice.micInstruction')}
                </p>
              </div>
              <div className="relative grid shrink-0 place-items-center">
                {glowActive && <span aria-hidden="true" className="siri-orb-halo pointer-events-none absolute -inset-1.5 rounded-full opacity-90 blur-sm" />}
                <button
                  type="button"
                  {...micHandlers}
                  className={clsx(
                    'relative grid size-14 shrink-0 place-items-center rounded-full transition disabled:cursor-not-allowed disabled:opacity-40',
                    listening ? 'bg-plum-950 text-paper-50 ring-2 ring-white/80' : 'bg-white/12 text-paper-50 hover:bg-white/20',
                  )}
                >
                  {listening ? <Mic size={24} /> : canMic ? <Mic size={24} /> : <MicOff size={24} />}
                </button>
              </div>
            </div>
          )}

          {listening && (!featured || hasOutcome) && (
            <div className="flex items-center gap-3 rounded-xl bg-white/8 px-3 py-2 text-sm" role="status">
              <span className="flex h-5 items-end gap-1" aria-hidden="true">
                {[0.5, 0.8, 1, 0.7, 0.9].map((k, i) => (
                  <span key={i} className="w-1 rounded-full bg-marigold-400 transition-[height]" style={{ height: `${Math.max(4, Math.min(20, level * 52 * k + 4))}px` }} />
                ))}
              </span>
              <span className="truncate text-paper-200">{partial ? <>{t('voice.hearing')} <em>{partial}</em></> : t('voice.listeningPrompt')}</span>
            </div>
          )}

          <div className="space-y-3">
            <p className="flex items-center justify-center gap-1.5 text-xs text-paper-300" role="status">
              <span aria-hidden="true" className={clsx('size-1.5 rounded-full', flow || serverVoice || browserVoice ? 'bg-ok' : 'bg-paper-400')} />
              {flow
                ? t('voice.flowStatus')
                : serverVoice
                  ? t('voice.wardRecogniser', { provider: sttEngine?.name ?? providers.data?.status.provider ?? '' })
                  : browserVoice
                    ? t('voice.browserSpeechAvail')
                    : t('voice.typingMode')}
            </p>
            {/* Wispr Flow: the hackathon's dictation engine, one tap away. */}
            <button
              type="button"
              onClick={() => {
                setFlow(!flow);
                inputRef.current?.focus();
              }}
              aria-pressed={flow}
              className={clsx(
                'flex w-full items-center justify-between gap-3 rounded-xl border px-3 py-2.5 text-start text-sm font-semibold transition',
                flow ? 'border-marigold-400 bg-marigold-400 text-plum-950' : 'border-white/20 bg-white/5 text-paper-50 hover:bg-white/10',
              )}
            >
              <span className="flex items-center gap-2">
                <Sparkle size={16} />
                {t('voice.dictateWithFlow')}
              </span>
              <span aria-hidden="true" className={clsx('relative h-5 w-9 shrink-0 rounded-full transition', flow ? 'bg-plum-950' : 'bg-white/25')}>
                <span className={clsx('absolute top-0.5 size-4 rounded-full bg-white transition-all', flow ? 'inset-s-4.5' : 'inset-s-0.5')} />
              </span>
            </button>
            {flow && <FlowHelp name={support?.name ?? language} engine={settings.data?.wisprConfigured ? 'wispr' : serverVoice ? 'local' : 'desktop'} />}
            {heard && !listening && (
              <p className="rounded-xl bg-white/8 px-3 py-2 text-sm text-paper-100" role="status">
                <span className="text-paper-300">{t('flow.heard', { engine: heard.engine })}:</span> “{heard.text}”
              </p>
            )}
            {interpret.isPending && (
              <p className="flex items-center gap-2 px-1 text-sm text-paper-200" role="status" aria-live="polite">
                <span className="size-3.5 animate-spin rounded-full border-2 border-current border-t-transparent" aria-hidden="true" />
                {t('voice.thinking')}
              </p>
            )}
            <form className="flex gap-2" onSubmit={(e) => { e.preventDefault(); void submit(text, dictated.current ? 'dictation' : 'typed'); }}>
              <label htmlFor="command" className="sr-only">{flow ? t('voice.dictateOrType') : t('voice.typeCommand')}</label>
              <input id="command" ref={inputRef} value={text} onChange={onCommandChange} onKeyDown={onCommandKeyDown} autoComplete="off"
                placeholder={pending?.proposal.armed
                  ? t('voice.sayConfirmCancel', { confirm: support?.examples?.confirm ?? 'haan', cancel: support?.examples?.cancel ?? 'nahi' })
                  : t('voice.inputPlaceholder')}
                lang={language} dir={isRTL(language) ? 'rtl' : 'ltr'}
                className="h-12 min-w-0 flex-1 rounded-xl border border-white/15 bg-white/10 px-3.5 text-base text-paper-50 placeholder:text-paper-400 focus:border-marigold-400 focus:outline-none" />
              <Button type="submit" variant="primary" size="md" className="h-12 rounded-xl px-4" loading={interpret.isPending}>{t('common.send')}</Button>
            </form>

            {flowSending && (
              <p className="text-xs font-medium text-marigold-300" role="status">{t('voice.flowSending')}</p>
            )}

            {/* Example commands in the chosen language: tap to send one. */}
            {!pending && !listening && support?.examples && (
              <div>
                <p className="text-[11px] font-semibold uppercase tracking-wide text-paper-300">{t('how.1.title')}</p>
                <div className="mt-1.5 flex flex-wrap gap-1.5" lang={language} dir={isRTL(language) ? 'rtl' : 'ltr'}>
                  {(['record', 'bp', 'due', 'query'] as const)
                    .map((k) => support.examples?.[k])
                    .filter((x): x is string => !!x)
                    .map((ex) => (
                      <button
                        key={ex}
                        type="button"
                        disabled={interpret.isPending}
                        onClick={() => {
                          setText(ex);
                          void submit(ex, 'typed');
                        }}
                        className="rounded-full border border-white/15 bg-white/8 px-2.5 py-1 text-xs text-paper-100 transition hover:border-marigold-400/60 hover:bg-white/15 disabled:opacity-50"
                      >
                        “{ex}”
                      </button>
                    ))}
                </div>
              </div>
            )}

            <div ref={outcomeRef} aria-live="polite" className="space-y-2.5 scroll-mb-4 empty:hidden">
              {error && <ErrorNote onDismiss={() => setError(null)}>{error}</ErrorNote>}
              {clarifyKey && (
                <div className="rounded-xl bg-marigold-300 p-3.5 text-plum-950">
                  <p className="flex items-center gap-2 text-sm font-semibold"><Clock size={16} /> {t(clarifyKey, clarifyParams)}</p>
                  {askBed && (
                    <div className="mt-2.5 flex flex-wrap gap-1.5">
                      {[1, 2, 3, 4, 5, 6].map((b) => (
                        <button key={b} type="button" aria-label={t('common.bed', { n: b })}
                          onClick={() => void submit(`Bed ${b}, ${lastSaid.current}`)}
                          className="size-10 rounded-xl bg-plum-950 text-base font-semibold text-paper-50">{b}</button>
                      ))}
                    </div>
                  )}
                </div>
              )}
              {answer && (
                <div className={`rounded-xl p-3.5 text-plum-900 ${answer.urgent ? 'border-2 border-alert bg-alert-soft' : 'bg-white'}`}>
                  <p className={`mb-1 flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wide ${answer.urgent ? 'text-alert' : 'text-plum-500'}`}>
                    {answer.urgent ? <AlertTriangle size={13} /> : <Speaker size={13} />} {t(answer.labelKey)}
                  </p>
                  <p className="text-base leading-snug">{answer.textKey ? t(answer.textKey) : answer.text}</p>
                  {note && (
                    <div className="mt-3 flex flex-wrap gap-2">
                      <button type="button" disabled={addNote.isPending}
                        onClick={() => void saveNote()}
                        className="rounded-xl bg-plum-950 px-3.5 py-2 text-sm font-semibold text-paper-50 disabled:opacity-60">
                        {t('voice.saveNote', { name: note.name, bed: note.bed })}
                      </button>
                      <button type="button" onClick={() => onBed?.(note.bed)}
                        className="rounded-xl border border-plum-200 px-3.5 py-2 text-sm font-semibold text-plum-900">
                        {t('voice.openBed', { bed: note.bed })}
                      </button>
                    </div>
                  )}
                </div>
              )}
              {savedKey && <p className="flex items-center gap-2 rounded-xl bg-ok px-3.5 py-2.5 text-sm font-semibold text-white" role="status"><Check size={16} /> {t(savedKey, savedParams)}</p>}
              {pending && (
                <ProposalCard pending={pending} armed={pending.proposal.armed} busy={action.isPending} requiresRepeat={!!requiresRepeat}
                  verified={verified} setVerified={setVerified} onConfirm={confirm} onCancel={cancel} onReplay={() => void readBackAndArm(pending)} i18n={i18n} />
              )}
            </div>

            <QuickEntry />
          </div>
        </div>
      </section>
    </div>
  );
}

function ProposalCard({ pending, armed, busy, requiresRepeat, verified, setVerified, onConfirm, onCancel, onReplay, i18n }: {
  pending: Pending; armed: boolean; busy: boolean; requiresRepeat: boolean; verified: boolean;
  setVerified: (v: boolean) => void; onConfirm: () => void; onCancel: () => void; onReplay: () => void; i18n: I18n;
}) {
  const { t } = i18n;
  const p = pending.proposal;
  const hints = verificationHints(p, i18n);
  return (
    <div className="rounded-2xl bg-paper-50 p-4 text-ink" role="alertdialog" aria-label={t('voice.confirmReadbackAria')}>
      <div className="flex items-center justify-between gap-2">
        <Badge tone="pending">{armed ? t('voice.awaitingHaan') : t('voice.readingBack')}</Badge>
        <button type="button" onClick={onReplay} className="flex items-center gap-1 rounded-full px-2 py-1 text-xs font-semibold text-plum-700 hover:bg-plum-900/5">
          <Speaker size={14} /> {t('voice.readAgain')}
        </button>
      </div>
      <p className="mt-3 text-lg leading-snug text-plum-900">{pending.readback.map((l) => l.text).join(' ')}</p>
      <ul className="mt-3 space-y-1 text-sm">
        {p.entries.map((e) => (
          <li key={e.encounterId + e.bed} className="flex flex-wrap gap-x-2">
            <strong>{t('common.bed', { n: e.bed })} · {e.name}</strong>
            {e.readings?.map((r) => <span key={r.field} className="text-ink-soft">{i18n.field(r.field)}: {i18n.value(r.field, r.value)}</span>)}
            {e.transition && <span className="text-ink-soft">{t('voice.stagePrefix', { stage: i18n.stage(e.transition.stage) })}</span>}
          </li>
        ))}
      </ul>
      {hints.length > 0 && (
        <ul className="mt-3 space-y-1 rounded-xl bg-marigold-300/30 p-3 text-sm text-plum-950" aria-label={t('voice.checkBeforeSavingAria')}>
          {hints.map((h) => <li key={h} className="flex items-start gap-1.5"><AlertTriangle size={14} className="mt-1 shrink-0" />{h}</li>)}
        </ul>
      )}
      {requiresRepeat && (
        <label className="mt-3 flex items-start gap-2 rounded-xl bg-alert-soft p-3 text-sm text-alert">
          <input type="checkbox" checked={verified} onChange={(e) => setVerified(e.target.checked)} className="mt-1 size-4" />
          <span><AlertTriangle size={14} className="mr-1 inline" />{t('voice.unusualRecheck')}</span>
        </label>
      )}
      <div className="mt-4 grid grid-cols-2 gap-2" data-outcome-actions>
        <Button variant="ok" size="lg" onClick={onConfirm} disabled={!armed || (requiresRepeat && !verified)} loading={busy}>
          <Check /> {t('bed.haanSave')}
        </Button>
        <Button variant="outline" size="lg" onClick={onCancel} className="text-plum-900">
          <X /> {t('bed.nahi')}
        </Button>
      </div>
    </div>
  );
}

/** What the nurse should check before saving: how the text was captured and
 * which values are easily misheard. */
function verificationHints(p: Proposal, i18n: I18n): string[] {
  const { t } = i18n;
  const out = new Set<string>();
  if (p.source?.kind === 'dictation') {
    out.add(p.source.provider === FLOW_PROVIDER ? t('voice.hintDictatedFlow') : t('voice.hintDictated'));
  }
  for (const a of p.ambiguities ?? []) {
    if (a.code === 'CONFUSABLE_NUMBER' && a.alternatives?.length) {
      out.add(t('voice.hintConfusable', {
        bed: a.bed,
        field: a.field ? i18n.field(a.field) : '',
        alts: a.alternatives.join(` ${t('common.or')} `),
      }));
    } else if (a.code === 'KEYWORD_REPAIRED' && a.heard) {
      out.add(t('voice.hintKeywordRepaired', { bed: a.bed, heard: a.heard }));
    } else if (a.code === 'UNVALIDATED_LANGUAGE') {
      out.add(t('voice.hintUnvalidatedLang', { bed: a.bed }));
    }
  }
  return [...out];
}
