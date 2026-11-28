import { useState } from 'react';
import type { Locale } from '../lib/types';

/** Provider recorded on every reading dictated through Wispr Flow. */
export const FLOW_PROVIDER = 'wispr-flow';

/**
 * How to pick the nurse's language in Flow. Sources: docs.wisprflow.ai "Use
 * Flow with multiple languages" (read 29 Nov 2026): Flow identifies Hindi
 * and English from speech; every other language must be selected, and only
 * one such language at a time; Hinglish must be selected and writes Hindi in
 * Latin letters. Flow's language list as seen in the installed app on the
 * same day: Assamese, Bengali, Gujarati, Marathi, Nepali, Sindhi, Tamil,
 * Telugu and Urdu (the product added Nepali and Sindhi because of it).
 * Kannada, Malayalam, Punjabi and Odia were not in it, so they are not
 * claimed.
 */
const FLOW_LISTED: Locale[] = ['as-IN', 'bn-IN', 'gu-IN', 'mr-IN', 'ne-IN', 'sd-IN', 'ta-IN', 'te-IN', 'ur-IN'];

export function flowLanguageTip(locale: Locale, name: string): string {
  if (locale === 'hi-IN') {
    return 'Flow recognises Hindi by itself. For Hindi mixed with English, choose Hinglish in Flow: it writes Hindi in Latin letters, which this box reads too.';
  }
  if (locale === 'en-IN') return 'Flow recognises English by itself.';
  if (FLOW_LISTED.includes(locale)) {
    return `Select ${name} in Flow → Settings → Languages. Flow cannot tell ${name} from speech alone, so keep only one such language selected.`;
  }
  return `${name} was not in Flow's language list when we checked. Dictate in Hindi, Hinglish or English (this box reads all three), or type ${name}; select it in Flow if it is added.`;
}

/** Text that arrived as a dictation app's insertion rather than keystrokes. */
export interface Burst {
  chars: number;
  started: number;
  last: number;
}

/**
 * A dictation app inserts a phrase at once (a paste, or synthetic typing far
 * faster than any hand); a nurse typing inserts one character at a time.
 * Returns the updated burst and whether it now looks dictated.
 */
export function trackInsertion(prev: Burst | null, inputType: string, inserted: number, now: number): { burst: Burst | null; dictated: boolean } {
  if (inserted <= 0 || !inputType.startsWith('insert')) return { burst: null, dictated: false };
  if (inputType === 'insertFromPaste' || inputType === 'insertFromDrop' || inputType === 'insertReplacementText' || inserted >= 4) {
    return { burst: null, dictated: true };
  }
  const burst = prev && now - prev.last < 30 ? { chars: prev.chars + inserted, started: prev.started, last: now } : { chars: inserted, started: now, last: now };
  return { burst, dictated: burst.chars >= 6 };
}

export function FlowHelp({ locale, name }: { locale: Locale; name: string }) {
  const [open, setOpen] = useState(false);
  return (
    <div className="mt-3 rounded-2xl border border-marigold-400/40 bg-white/5 p-3 text-sm text-paper-200">
      <p className="text-paper-100">
        <strong className="text-marigold-300">Wispr Flow dictation is on.</strong> Hold <kbd className="kbd">Ctrl</kbd> + <kbd className="kbd">Win</kbd> (Windows)
        or <kbd className="kbd">Fn</kbd> (Mac), speak the command into this box, and release. It is sent by itself and read back before anything is saved.
      </p>
      <button type="button" onClick={() => setOpen((o) => !o)} aria-expanded={open}
        className="mt-1 font-semibold text-marigold-300 underline underline-offset-4">
        {open ? 'Hide Flow tips' : 'Flow tips'}
      </button>
      {open && (
        <ul className="mt-2 list-disc space-y-1 pl-5">
          <li>{flowLanguageTip(locale, name)}</li>
          <li>Save the same way: dictate “Yes, that’s correct” or “Haan, sahi hai”; cancel with “No, that’s wrong” or “Nahi”.</li>
          <li>Use hold-to-talk rather than hands-free (<kbd className="kbd">Ctrl</kbd> + <kbd className="kbd">Win</kbd> + <kbd className="kbd">Space</kbd>), so Flow does not type the spoken read-back.</li>
          <li>Add FHR, partograph, cervix and oxytocin to Flow’s dictionary.</li>
          <li>Flow rewrites what it hears and gives no confidence score, so every dictated value is marked unverified and the commonly confused alternatives (140, 114, 104) are shown. Check them before you save.</li>
        </ul>
      )}
    </div>
  );
}
