// Voice capture and spoken output.
//
// Capture prefers the ward server's own recogniser (local whisper.cpp; audio
// never leaves the hospital) over the streaming WebSocket. The browser's
// WebRTC audio processing (echo cancellation, noise suppression, automatic
// gain) cleans the signal on the device first: labour rooms are loud. When
// no server recogniser is configured, the browser's own speech recognition
// can stand in, but it may send audio to the browser vendor, so the UI says
// so before using it. Typing always works.

import { getToken, newId, request } from './api';
import type { InterpretResult, Locale } from './types';

export type CaptureEvent =
  | { type: 'listening' }
  | { type: 'level'; value: number }
  | { type: 'speech'; active: boolean }
  | { type: 'partial'; text: string }
  | { type: 'final'; text: string }
  | { type: 'interpretation'; result: InterpretResult; idempotencyKey?: string }
  | { type: 'error'; message: string }
  | { type: 'stopped' };

export interface Capture {
  stop(): void;
}

export const MIC_CONSTRAINTS: MediaTrackConstraints = {
  echoCancellation: true,
  noiseSuppression: true,
  autoGainControl: true,
  channelCount: 1,
};

/** Stream the microphone to /api/v1/voice/stream for server recognition. */
export async function startServerStream(opts: {
  language: Locale;
  sessionId?: string;
  onEvent: (e: CaptureEvent) => void;
}): Promise<Capture> {
  const media = await navigator.mediaDevices.getUserMedia({ audio: MIC_CONSTRAINTS });
  const ctx = new AudioContext();
  await ctx.audioWorklet.addModule('/pcm-worklet.js');
  const source = ctx.createMediaStreamSource(media);
  const node = new AudioWorkletNode(ctx, 'pcm-downsampler');
  const protocols = ['pehli-saans.v1'];
  const token = getToken();
  if (token) protocols.push(`bearer.${token}`);
  const scheme = location.protocol === 'https:' ? 'wss' : 'ws';
  const ws = new WebSocket(`${scheme}://${location.host}/api/v1/voice/stream`, protocols);
  ws.binaryType = 'arraybuffer';
  let open = false;
  const cleanup = () => {
    node.port.onmessage = null;
    source.disconnect();
    node.disconnect();
    media.getTracks().forEach((t) => t.stop());
    void ctx.close();
  };
  ws.onopen = () => {
    open = true;
    ws.send(JSON.stringify({ type: 'start', language: opts.language, sampleRate: 16000, sessionId: opts.sessionId ?? newId(), interpret: true }));
    opts.onEvent({ type: 'listening' });
  };
  ws.onmessage = (msg) => {
    if (typeof msg.data !== 'string') return;
    const e = JSON.parse(msg.data) as Record<string, unknown>;
    switch (e.type) {
      case 'speech_start':
        opts.onEvent({ type: 'speech', active: true });
        break;
      case 'speech_end':
        opts.onEvent({ type: 'speech', active: false });
        break;
      case 'partial':
        opts.onEvent({ type: 'partial', text: String(e.transcript ?? '') });
        break;
      case 'final':
        opts.onEvent({ type: 'final', text: String(e.transcript ?? '') });
        break;
      case 'interpretation':
        opts.onEvent({ type: 'interpretation', result: e.result as InterpretResult, idempotencyKey: e.idempotencyKey as string });
        break;
      case 'error':
        opts.onEvent({ type: 'error', message: String(e.message ?? 'Voice stream error.') });
        break;
      case 'stopped':
        opts.onEvent({ type: 'stopped' });
        break;
    }
  };
  ws.onerror = () => opts.onEvent({ type: 'error', message: 'The voice stream could not connect.' });
  ws.onclose = () => {
    cleanup();
    opts.onEvent({ type: 'stopped' });
  };
  node.port.onmessage = (msg: MessageEvent<{ pcm: ArrayBuffer; level: number }>) => {
    opts.onEvent({ type: 'level', value: msg.data.level });
    if (open && ws.readyState === WebSocket.OPEN) ws.send(msg.data.pcm);
  };
  source.connect(node);
  return {
    stop() {
      if (ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify({ type: 'stop' }));
      setTimeout(() => ws.close(), 1500);
      cleanup();
    },
  };
}

interface SpeechRecognitionLike {
  lang: string;
  continuous: boolean;
  interimResults: boolean;
  onresult: ((e: { resultIndex: number; results: ArrayLike<{ isFinal: boolean; 0: { transcript: string } }> }) => void) | null;
  onerror: ((e: { error: string }) => void) | null;
  onend: (() => void) | null;
  start(): void;
  stop(): void;
}

function recognitionCtor(): (new () => SpeechRecognitionLike) | undefined {
  const w = window as unknown as Record<string, unknown>;
  return (w.SpeechRecognition ?? w.webkitSpeechRecognition) as (new () => SpeechRecognitionLike) | undefined;
}

export function browserRecognitionAvailable(): boolean {
  return typeof window !== 'undefined' && !!recognitionCtor();
}

/** The browser's own recogniser, continuous with interim results. */
export function startBrowserRecognition(opts: { language: Locale; onEvent: (e: CaptureEvent) => void }): Capture {
  const Ctor = recognitionCtor();
  if (!Ctor) throw new Error('Speech recognition is not available in this browser.');
  const r = new Ctor();
  r.lang = opts.language;
  r.continuous = true;
  r.interimResults = true;
  let stopped = false;
  r.onresult = (e) => {
    for (let i = e.resultIndex; i < e.results.length; i++) {
      const res = e.results[i];
      if (!res) continue;
      const text = res[0].transcript.trim();
      opts.onEvent(res.isFinal ? { type: 'final', text } : { type: 'partial', text });
    }
  };
  r.onerror = (e) => {
    if (e.error === 'no-speech' || e.error === 'aborted') return;
    opts.onEvent({ type: 'error', message: e.error === 'not-allowed' ? 'Microphone permission was refused.' : `Recognition error: ${e.error}` });
  };
  // Keep listening through a shift: the browser ends sessions on silence.
  r.onend = () => {
    if (!stopped) {
      try {
        r.start();
      } catch {
        opts.onEvent({ type: 'stopped' });
      }
    } else opts.onEvent({ type: 'stopped' });
  };
  r.start();
  opts.onEvent({ type: 'listening' });
  return {
    stop() {
      stopped = true;
      r.stop();
    },
  };
}

let currentAudio: HTMLAudioElement | null = null;
let currentUrl: string | null = null;
let currentMode: 'server' | 'browser' | null = null;
let isPaused = false;
let speakSeq = 0;

/** Indian voices, preferred by name when the browser has several. */
const INDIAN_VOICES = ['Rishi', 'Aman', 'Tara', 'Veena', 'Lekha', 'Vani', 'Geeta', 'Piya', 'Soumya', 'Google'];

/**
 * The browser voice for a language: the same language and region first
 * (an Indian English voice for en-IN, never an American one when an Indian
 * one exists), then any voice of the same language. Never a voice of
 * another language, which would mispronounce every word.
 */
export function pickVoice(language: Locale, voices: SpeechSynthesisVoice[] = speechSynthesis.getVoices()): SpeechSynthesisVoice | undefined {
  const norm = (l: string) => l.replace('_', '-').toLowerCase();
  const lang = language.toLowerCase();
  const rank = (v: SpeechSynthesisVoice) => {
    const i = INDIAN_VOICES.findIndex((n) => v.name.startsWith(n));
    return i < 0 ? INDIAN_VOICES.length : i;
  };
  const exact = voices.filter((v) => norm(v.lang) === lang).sort((a, b) => rank(a) - rank(b));
  if (exact[0]) return exact[0];
  const base = lang.slice(0, 2);
  return voices.filter((v) => norm(v.lang).split('-')[0] === base).sort((a, b) => rank(a) - rank(b))[0];
}

/**
 * Speak through the ward's own voice engine, which has Indian voices for
 * every language: a read-back, alert, narration or phrase by reference, or a
 * short prompt of the app's own wording. If the engine cannot, the
 * browser's voice for the same language speaks the same text.
 */
export async function speak(opts: { request?: Record<string, unknown>; text: string; language: Locale; rate?: number; server?: boolean; onEnd?: () => void }): Promise<'server' | 'browser' | 'none'> {
  stopSpeaking();
  const seq = speakSeq;
  const finish = () => {
    if (seq === speakSeq) {
      currentMode = null;
      isPaused = false;
      opts.onEnd?.();
    }
  };
  const body = opts.request ?? (opts.text ? { prompt: opts.text } : undefined);
  if (body && opts.server !== false) {
    try {
      const wav = await request<Blob>('/voice/speak', { method: 'POST', body: { language: opts.language, ...(opts.rate ? { rate: opts.rate } : {}), ...body }, accept: 'blob' });
      if (seq !== speakSeq) return 'none';
      const url = URL.createObjectURL(wav);
      const audio = new Audio(url);
      currentAudio = audio;
      currentUrl = url;
      currentMode = 'server';
      const done = () => {
        if (currentUrl === url) {
          URL.revokeObjectURL(url);
          currentUrl = null;
        }
        if (currentAudio === audio) currentAudio = null;
        finish();
      };
      audio.onended = done;
      audio.onerror = done;
      // If paused while synthesis was still in flight, keep audio ready at 0:00.
      if (isPaused) return 'server';
      await audio.play();
      if (seq !== speakSeq) {
        audio.pause();
        done();
        return 'none';
      }
      return 'server';
    } catch {
      if (seq !== speakSeq) return 'none';
      /* no engine for this language: fall through */
    }
  }
  if ('speechSynthesis' in window && opts.text) {
    // Voices load asynchronously; until they have, let the browser choose
    // by language. Once loaded, never speak in another language's voice.
    const loaded = speechSynthesis.getVoices().length > 0;
    const voice = loaded ? pickVoice(opts.language) : undefined;
    if (loaded && !voice) {
      finish();
      return 'none';
    }
    const u = new SpeechSynthesisUtterance(opts.text);
    u.lang = opts.language;
    u.rate = opts.rate ?? 0.95;
    if (voice) u.voice = voice;
    u.onend = finish;
    u.onerror = finish;
    currentMode = 'browser';
    speechSynthesis.speak(u);
    if (isPaused) speechSynthesis.pause();
    return 'browser';
  }
  finish();
  return 'none';
}

export function pauseSpeaking(): void {
  isPaused = true;
  if (currentAudio) {
    currentAudio.pause();
  } else if (currentMode === 'browser' && typeof window !== 'undefined' && 'speechSynthesis' in window) {
    speechSynthesis.pause();
  }
}

export function resumeSpeaking(): boolean {
  isPaused = false;
  if (currentAudio) {
    void currentAudio.play();
    return true;
  }
  if (currentMode === 'browser' && typeof window !== 'undefined' && 'speechSynthesis' in window && (speechSynthesis.paused || speechSynthesis.speaking)) {
    speechSynthesis.resume();
    return true;
  }
  return false;
}

export function restartSpeaking(): boolean {
  isPaused = false;
  if (currentAudio) {
    currentAudio.currentTime = 0;
    void currentAudio.play();
    return true;
  }
  return false;
}

export function stopSpeaking(): void {
  speakSeq++;
  isPaused = false;
  currentMode = null;
  if (currentAudio) {
    currentAudio.onended = null;
    currentAudio.onerror = null;
    currentAudio.pause();
    currentAudio = null;
  }
  if (currentUrl) {
    URL.revokeObjectURL(currentUrl);
    currentUrl = null;
  }
  if (typeof window !== 'undefined' && 'speechSynthesis' in window) speechSynthesis.cancel();
}

/** A push-to-talk recording: stop() returns the clip as 16 kHz mono WAV. */
export interface ClipRecorder {
  stop(): Promise<Blob>;
  cancel(): void;
}

/** Wraps 16-bit mono PCM at 16 kHz in a WAV header. */
export function pcmToWav(chunks: Int16Array[]): Blob {
  const samples = chunks.reduce((n, c) => n + c.length, 0);
  const buf = new ArrayBuffer(44 + samples * 2);
  const v = new DataView(buf);
  const str = (o: number, s: string) => [...s].forEach((ch, i) => v.setUint8(o + i, ch.charCodeAt(0)));
  str(0, 'RIFF');
  v.setUint32(4, 36 + samples * 2, true);
  str(8, 'WAVEfmt ');
  v.setUint32(16, 16, true);
  v.setUint16(20, 1, true);
  v.setUint16(22, 1, true);
  v.setUint32(24, 16000, true);
  v.setUint32(28, 32000, true);
  v.setUint16(32, 2, true);
  v.setUint16(34, 16, true);
  str(36, 'data');
  v.setUint32(40, samples * 2, true);
  let o = 44;
  for (const c of chunks) for (const s of c) { v.setInt16(o, s, true); o += 2; }
  return new Blob([buf], { type: 'audio/wav' });
}

/** Records the microphone until stop(), for Wispr Flow push-to-talk. */
export async function recordClip(onLevel?: (level: number) => void): Promise<ClipRecorder> {
  const media = await navigator.mediaDevices.getUserMedia({ audio: MIC_CONSTRAINTS });
  const ctx = new AudioContext();
  await ctx.audioWorklet.addModule('/pcm-worklet.js');
  const source = ctx.createMediaStreamSource(media);
  const node = new AudioWorkletNode(ctx, 'pcm-downsampler');
  const chunks: Int16Array[] = [];
  node.port.onmessage = (msg: MessageEvent<{ pcm: ArrayBuffer; level: number }>) => {
    chunks.push(new Int16Array(msg.data.pcm));
    onLevel?.(msg.data.level);
  };
  source.connect(node);
  const close = () => {
    node.port.onmessage = null;
    source.disconnect();
    node.disconnect();
    media.getTracks().forEach((t) => t.stop());
    void ctx.close();
  };
  return {
    async stop() {
      // Let the last 100 ms frame arrive before closing.
      await new Promise((r) => setTimeout(r, 150));
      close();
      return pcmToWav(chunks);
    },
    cancel: close,
  };
}

/** Sends a push-to-talk clip to Wispr Flow (or the ward's recogniser). */
export async function transcribeFlow(clip: Blob, language: Locale): Promise<{ text: string; engine: string; fallback?: string }> {
  return request(`/voice/flow?language=${encodeURIComponent(language)}`, { method: 'POST', rawBody: clip, contentType: 'audio/wav' });
}
