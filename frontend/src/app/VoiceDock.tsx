import clsx from 'clsx';
import { useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router';
import { AlertTriangle, Check, Clock, Mic, MicOff, Speaker, X } from '../components/icons';
import { Badge, Button, ErrorNote } from '../components/ui';
import { describeError } from '../lib/api';
import { isRTL, pick, value as formatValue, FIELD_LABEL } from '../lib/format';
import { useInterpret, useLanguages, useProposalAction, useProviders } from '../lib/queries';
import type { InterpretResult, Messages, Proposal, ReadbackLine } from '../lib/types';
import { browserRecognitionAvailable, speak, startBrowserRecognition, startServerStream, type Capture } from '../lib/voice';
import { usePrefs } from './prefs';
import { QuickEntry } from './QuickEntry';
import { FLOW_PROVIDER, FlowHelp, trackInsertion, type Burst } from './WisprFlow';

// Shown until the language list loads; then each language's own tested examples.
const FALLBACK_EXAMPLES = ['Bed teen, dhadkan ek sau chalis', 'Kiski dhadkan baaki hai?', 'Bed chaar ka haal?'];
const EXAMPLE_ORDER = ['record', 'bp', 'contractions', 'due', 'query'];

const CLARIFY: Record<string, string> = {
  BED_REQUIRED: 'Which bed? Say or tap the bed number first.',
  BED_VALUE_COUNT: 'The number of beds and values did not match. Say each bed with its value.',
  UNRESOLVED_MEASUREMENT: 'I could not read a value. Say the bed, then the reading: “Bed 3, FHR 140”.',
  OBSERVATION_REQUIRED: 'Which reading? Say it after the bed: “Bed 3, FHR 140”.',
  UNRESOLVED_TIME: 'The time was unclear. Say it again.',
  REPEAT_COMMAND: 'That sounded like a command. Please repeat it with the bed number first.',
};

/** Wait after Flow stops typing before sending what it typed. */
const FLOW_SEND_DELAY_MS = 900;
const MODIFIER_KEYS = new Set(['Control', 'Meta', 'Alt', 'Shift', 'OS', 'Fn', 'FnLock', 'Hyper', 'Super', 'AltGraph']);

type SourceKind = 'typed' | 'speech' | 'dictation';

type Pending = { proposal: Proposal; readback: ReadbackLine[] };

export function VoiceDock({ onBed }: { onBed?: (bed: number) => void }) {
  const { language, sessionId, flow, setFlow } = usePrefs();
  const providers = useProviders();
  const languages = useLanguages();
  const support = languages.data?.find((l) => l.locale === language);
  const examples = support?.examples ? EXAMPLE_ORDER.flatMap((k) => (support.examples![k] ? [support.examples![k]!] : [])) : FALLBACK_EXAMPLES;
  const interpret = useInterpret();
  const action = useProposalAction();
  const [text, setText] = useState('');
  const [partial, setPartial] = useState('');
  const [pending, setPending] = useState<Pending | null>(null);
  const [answer, setAnswer] = useState<{ label: string; text: string } | null>(null);
  const navigate = useNavigate();
  const [clarify, setClarify] = useState<string | null>(null);
  const [saved, setSaved] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [listening, setListening] = useState(false);
  const [level, setLevel] = useState(0);
  const [verified, setVerified] = useState(false);
  const [browserConsent, setBrowserConsent] = useState(false);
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

  const serverVoice = providers.data?.status.available ?? false;
  // Read back with the ward's speech engine when it has one; otherwise the
  // browser's voice, without a request that can only fail.
  const serverSpeech = providers.data?.status.providers?.some((p) => p.capability === 'tts' && p.breaker !== 'open') ?? false;
  const browserVoice = browserRecognitionAvailable();

  const reset = () => {
    setAnswer(null);
    setClarify(null);
    setSaved(null);
    setError(null);
  };

  async function readBackAndArm(p: Pending) {
    const line = p.readback.map((l) => l.text).join(' ');
    const request = { proposalId: p.proposal.id, sessionId: p.proposal.sessionId, version: p.proposal.version, bed: p.proposal.entries[0]?.bed ?? 0 };
    await speak({ ...(serverSpeech ? { request } : {}), text: line, language });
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
      setSaved('Saved and time-stamped.');
      return;
    }
    if (result.intent === 'cancel') {
      setPending(null);
      setSaved('Cancelled. Nothing was saved.');
      return;
    }
    if ('answer' in result && result.answer) {
      const said = pick(result.answer as Messages, language);
      setAnswer({ label: 'Answer from the chart', text: said });
      void speak({ text: said, language });
      return;
    }
    if (result.intent === 'handover') {
      setAnswer({ label: 'Handover', text: 'Opening the ward handover.' });
      void navigate('/app/handover');
      return;
    }
    if (result.intent === 'phrase' && 'texts' in result) {
      // A phrasebook line for the mother ("please drink some water").
      const said = pick(result.texts as Messages, language);
      setAnswer({ label: 'Phrase for the mother', text: said });
      void speak({ text: said, language });
      return;
    }
    if (result.intent === 'clarify') {
      setClarify(CLARIFY[String((result as { code?: string }).code)] ?? 'Please say that again with the bed number first.');
      return;
    }
    setClarify('That is not on the chart. Start with the bed number.');
  }

  function stopFlowTimer() {
    window.clearTimeout(flowTimer.current);
    flowTimer.current = undefined;
    setFlowSending(false);
  }

  async function submit(transcript: string, kind: SourceKind = 'typed') {
    const t = transcript.trim();
    stopFlowTimer();
    dictated.current = false;
    editing.current = false;
    burst.current = null;
    if (!t) return;
    reset();
    const p = pendingRef.current;
    try {
      // Typed or dictated text: detect the language from what was written (a
      // Tamil nurse may still type Hinglish, Flow may write Hinglish), falling
      // back to hers. Speech: the browser recogniser listened in her language.
      const result = await interpret.mutateAsync({
        transcript: t, sessionId, kind,
        ...(kind === 'dictation' ? { provider: FLOW_PROVIDER } : {}),
        ...(kind === 'speech' ? { language } : { language: 'auto' as const, fallbackLanguage: language }),
        ...(p?.proposal.armed ? { proposalId: p.proposal.id, proposalVersion: p.proposal.version } : {}),
      });
      handleResult(result);
      setText('');
    } catch (e) {
      setError(describeError(e));
    }
    // Keep the box focused so Flow types the next command (or "haan") into it.
    if (flow) inputRef.current?.focus();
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

  async function confirm() {
    if (!pending) return;
    try {
      await action.mutateAsync({ action: 'confirm', proposal: pending.proposal, verifiedExceptions: verified });
      setPending(null);
      setSaved('Saved and time-stamped.');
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
    setSaved('Cancelled. Nothing was saved.');
  }

  async function toggleMic() {
    if (listening) {
      capture.current?.stop();
      capture.current = null;
      setListening(false);
      setLevel(0);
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
      setError(e instanceof DOMException && e.name === 'NotAllowedError' ? 'Microphone permission was refused. Tap to type instead.' : describeError(e));
    }
  }

  useEffect(() => () => {
    capture.current?.stop();
    window.clearTimeout(flowTimer.current);
  }, []);

  // On a phone the read-back appears below the fold: bring it into view so
  // the nurse sees what she is confirming, moving the page as little as
  // possible.
  const outcomeKey = `${pending?.proposal.id ?? ''}|${clarify ?? ''}|${answer?.text ?? ''}|${saved ?? ''}|${error ?? ''}`;
  useEffect(() => {
    if (outcomeKey === '||||') return;
    const reduce = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    outcomeRef.current?.scrollIntoView({ block: 'nearest', behavior: reduce ? 'auto' : 'smooth' });
  }, [outcomeKey]);

  const canMic = serverVoice || (browserVoice && browserConsent);
  const requiresRepeat = pending?.proposal.entries.some((e) => e.requiresRepeat || e.readings?.some((r) => r.requiresRepeat));

  return (
    <section aria-label="Voice charting" className="clinical rounded-[26px] bg-plum-900 p-5 text-paper-50 shadow-[0_30px_80px_-40px_rgb(23_7_18/0.9)]">
      <div className="flex items-center justify-between gap-3">
        <div>
          <p className="eyebrow text-marigold-300">Voice charting</p>
          <p className="text-sm text-paper-300">
            {flow ? 'Wispr Flow dictation · every value verified on read-back'
              : serverVoice ? `Ward recogniser: ${providers.data?.status.provider}` : browserVoice ? 'No ward recogniser · browser speech available' : 'Typing mode · no recogniser configured'}
          </p>
          <button type="button" onClick={() => { setFlow(!flow); inputRef.current?.focus(); }} aria-pressed={flow}
            className={clsx('mt-2 inline-flex items-center gap-2 rounded-full border px-3 py-1 text-xs font-semibold transition',
              flow ? 'border-marigold-400 bg-marigold-400 text-plum-950' : 'border-white/20 text-paper-200 hover:bg-white/10')}>
            <span aria-hidden="true" className={clsx('size-2 rounded-full', flow ? 'bg-plum-950' : 'bg-paper-400')} />
            Dictate with Wispr Flow
          </button>
        </div>
        <button type="button" onClick={toggleMic} disabled={!canMic}
          aria-pressed={listening} aria-label={listening ? 'Stop listening' : 'Start listening'}
          className={clsx('grid size-16 shrink-0 place-items-center rounded-full transition disabled:cursor-not-allowed disabled:opacity-40',
            listening ? 'animate-pulse-ring bg-marigold-400 text-plum-950' : 'bg-white/10 text-paper-50 hover:bg-white/15')}>
          {listening ? <Mic size={26} /> : canMic ? <Mic size={26} /> : <MicOff size={26} />}
        </button>
      </div>

      {support && (
        <p className="mt-3 text-xs text-paper-300" role="status">
          {support.native}: typed commands ✓
          {support.spokenValidated
            ? ' · spoken commands validated'
            : ' · spoken commands work, but every value is read back digit by digit to verify (not yet validated on recorded speech)'}
        </p>
      )}

      {flow && <FlowHelp locale={language} name={support?.name ?? 'your language'} />}

      {!serverVoice && browserVoice && !browserConsent && !flow && (
        <div className="mt-4 rounded-2xl bg-white/5 p-3 text-sm text-paper-200">
          The ward has no local recogniser. Your browser can recognise speech, but it may send audio to the browser vendor.
          <button type="button" onClick={() => setBrowserConsent(true)} className="ml-1 font-semibold text-marigold-300 underline underline-offset-4">Use browser speech for this session</button>
        </div>
      )}

      {listening && (
        <div className="mt-4 flex items-center gap-3" role="status">
          <span className="flex h-6 items-end gap-1" aria-hidden="true">
            {[0.5, 0.8, 1, 0.7, 0.9].map((k, i) => (
              <span key={i} className="w-1.5 rounded-full bg-marigold-400 transition-[height]" style={{ height: `${Math.max(4, Math.min(24, level * 60 * k + 4))}px` }} />
            ))}
          </span>
          <span className="text-paper-200">{partial ? <>Hearing: <em>{partial}</em></> : 'Listening… start with the bed number.'}</span>
        </div>
      )}

      <form className="mt-4 flex gap-2" onSubmit={(e) => { e.preventDefault(); void submit(text, dictated.current ? 'dictation' : 'typed'); }}>
        <label htmlFor="command" className="sr-only">{flow ? 'Dictate with Wispr Flow or type a command' : 'Type a command'}</label>
        <input id="command" ref={inputRef} value={text} onChange={onCommandChange} onKeyDown={onCommandKeyDown} autoComplete="off"
          placeholder={pending?.proposal.armed ? `Say “${support?.examples?.confirm ?? 'haan'}” or “${support?.examples?.cancel ?? 'nahi'}”`
            : flow ? 'Hold the Flow key and speak…' : examples[0]}
          lang={language} dir={isRTL(language) ? 'rtl' : 'ltr'}
          className="h-14 min-w-0 flex-1 rounded-2xl border border-white/15 bg-white/10 px-4 text-lg text-paper-50 placeholder:text-paper-400 focus:border-marigold-400 focus:outline-none" />
        <Button type="submit" variant="primary" size="lg" loading={interpret.isPending}>Send</Button>
      </form>

      {flowSending && (
        <p className="mt-2 text-sm text-marigold-300" role="status">Flow typed this. Sending… press any key to edit first.</p>
      )}

      {!pending && (
        <div className="mt-3 flex flex-wrap gap-1.5">
          {examples.map((ex) => (
            <button key={ex} type="button" onClick={() => void submit(ex)} className="rounded-full border border-white/15 px-3 py-1.5 text-xs text-paper-200 hover:bg-white/10">
              {ex}
            </button>
          ))}
        </div>
      )}

      <div ref={outcomeRef} aria-live="polite" className="mt-4 space-y-3 scroll-mb-4">
        {error && <ErrorNote onDismiss={() => setError(null)}>{error}</ErrorNote>}
        {clarify && (
          <div className="rounded-2xl bg-marigold-300 p-4 text-plum-950">
            <p className="flex items-center gap-2 font-semibold"><Clock size={18} /> {clarify}</p>
            <div className="mt-3 flex flex-wrap gap-2">
              {[1, 2, 3, 4, 5, 6].map((b) => (
                <button key={b} type="button" onClick={() => setText((t) => `Bed ${b}, ${t}`)} className="size-12 rounded-xl bg-plum-950 text-lg font-semibold text-paper-50">{b}</button>
              ))}
            </div>
          </div>
        )}
        {answer && (
          <div className="rounded-2xl bg-white p-4 text-plum-900">
            <p className="mb-1 flex items-center gap-1.5 text-xs font-semibold text-plum-500"><Speaker size={14} /> {answer.label}</p>
            <p className="text-lg leading-snug">{answer.text}</p>
          </div>
        )}
        {saved && <p className="flex items-center gap-2 rounded-2xl bg-ok px-4 py-3 font-semibold text-white" role="status"><Check size={18} /> {saved}</p>}
        {pending && (
          <ProposalCard pending={pending} armed={pending.proposal.armed} busy={action.isPending} requiresRepeat={!!requiresRepeat}
            verified={verified} setVerified={setVerified} onConfirm={confirm} onCancel={cancel} onReplay={() => void readBackAndArm(pending)} />
        )}
      </div>

      <QuickEntry />
    </section>
  );
}

function ProposalCard({ pending, armed, busy, requiresRepeat, verified, setVerified, onConfirm, onCancel, onReplay }: {
  pending: Pending; armed: boolean; busy: boolean; requiresRepeat: boolean; verified: boolean;
  setVerified: (v: boolean) => void; onConfirm: () => void; onCancel: () => void; onReplay: () => void;
}) {
  const p = pending.proposal;
  const hints = verificationHints(p);
  return (
    <div className="rounded-2xl bg-paper-50 p-4 text-ink" role="alertdialog" aria-label="Confirm the read-back">
      <div className="flex items-center justify-between gap-2">
        <Badge tone="pending">{armed ? 'Awaiting “haan”' : 'Reading back…'}</Badge>
        <button type="button" onClick={onReplay} className="flex items-center gap-1 rounded-full px-2 py-1 text-xs font-semibold text-plum-700 hover:bg-plum-900/5">
          <Speaker size={14} /> Read again
        </button>
      </div>
      <p className="mt-3 text-lg leading-snug text-plum-900">{pending.readback.map((l) => l.text).join(' ')}</p>
      <ul className="mt-3 space-y-1 text-sm">
        {p.entries.map((e) => (
          <li key={e.encounterId + e.bed} className="flex flex-wrap gap-x-2">
            <strong>Bed {e.bed} · {e.name}</strong>
            {e.readings?.map((r) => <span key={r.field} className="text-ink-soft">{FIELD_LABEL[r.field] ?? r.field}: {formatValue(r.field, r.value)}</span>)}
            {e.transition && <span className="text-ink-soft">Stage: {e.transition.stage}</span>}
          </li>
        ))}
      </ul>
      {hints.length > 0 && (
        <ul className="mt-3 space-y-1 rounded-xl bg-marigold-300/30 p-3 text-sm text-plum-950" aria-label="Check before saving">
          {hints.map((h) => <li key={h} className="flex items-start gap-1.5"><AlertTriangle size={14} className="mt-1 shrink-0" />{h}</li>)}
        </ul>
      )}
      {requiresRepeat && (
        <label className="mt-3 flex items-start gap-2 rounded-xl bg-alert-soft p-3 text-sm text-alert">
          <input type="checkbox" checked={verified} onChange={(e) => setVerified(e.target.checked)} className="mt-1 size-4" />
          <span><AlertTriangle size={14} className="mr-1 inline" />This value is unusual. I have rechecked it at the bedside.</span>
        </label>
      )}
      <div className="mt-4 grid grid-cols-2 gap-2">
        <Button variant="ok" size="lg" onClick={onConfirm} disabled={!armed || (requiresRepeat && !verified)} loading={busy}>
          <Check /> Haan · save
        </Button>
        <Button variant="outline" size="lg" onClick={onCancel} className="text-plum-900">
          <X /> Nahi
        </Button>
      </div>
    </div>
  );
}

/** What the nurse should check before saving: how the text was captured and
 * which values are easily misheard. */
function verificationHints(p: Proposal): string[] {
  const out = new Set<string>();
  if (p.source?.kind === 'dictation') out.add(`Dictated${p.source.provider === FLOW_PROVIDER ? ' with Wispr Flow' : ''}: no recogniser confidence, so check each value.`);
  for (const a of p.ambiguities ?? []) {
    if (a.code === 'CONFUSABLE_NUMBER' && a.alternatives?.length) {
      out.add(`Bed ${a.bed} ${FIELD_LABEL[a.field ?? ''] ?? a.field ?? ''}: easily confused with ${a.alternatives.join(' or ')}. Check the number.`);
    } else if (a.code === 'KEYWORD_REPAIRED' && a.heard) {
      out.add(`Bed ${a.bed}: “${a.heard}” was read as a chart word. Check the field.`);
    } else if (a.code === 'UNVALIDATED_LANGUAGE') {
      out.add(`Bed ${a.bed}: speech in this language is not yet validated. Check each value.`);
    }
  }
  return [...out];
}
