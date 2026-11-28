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

/**
 * Speak through the ward's own voice engine (POST /voice/speak, which only
 * speaks server-held text such as a read-back or alert). Without an engine,
 * fall back to the browser's voices with the same text.
 */
export async function speak(opts: { request?: Record<string, unknown>; text: string; language: Locale; rate?: number }): Promise<'server' | 'browser' | 'none'> {
  stopSpeaking();
  if (opts.request) {
    try {
      const wav = await request<Blob>('/voice/speak', { method: 'POST', body: { language: opts.language, ...opts.request }, accept: 'blob' });
      const url = URL.createObjectURL(wav);
      currentAudio = new Audio(url);
      currentAudio.onended = () => URL.revokeObjectURL(url);
      await currentAudio.play();
      return 'server';
    } catch {
      /* no engine: fall through */
    }
  }
  if ('speechSynthesis' in window && opts.text) {
    const u = new SpeechSynthesisUtterance(opts.text);
    u.lang = opts.language;
    u.rate = opts.rate ?? 0.95;
    const voice = speechSynthesis.getVoices().find((v) => v.lang.replace('_', '-').startsWith(opts.language.slice(0, 2)));
    if (voice) u.voice = voice;
    speechSynthesis.speak(u);
    return 'browser';
  }
  return 'none';
}

export function stopSpeaking(): void {
  currentAudio?.pause();
  currentAudio = null;
  if (typeof window !== 'undefined' && 'speechSynthesis' in window) speechSynthesis.cancel();
}
