import { useState } from 'react';
import { enIN, interpolate, useI18n, type I18n } from '../i18n';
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

const defaultT: I18n['t'] = (key, params) => interpolate(enIN[key], params);

export function flowLanguageTip(locale: Locale, name: string, t: I18n['t'] = defaultT): string {
  if (locale === 'hi-IN') return t('flow.langHi');
  if (locale === 'en-IN') return t('flow.langEn');
  if (FLOW_LISTED.includes(locale)) return t('flow.langListed', { name });
  return t('flow.langUnlisted', { name });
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
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  return (
    <div className="mt-3 rounded-2xl border border-marigold-400/40 bg-white/5 p-3 text-sm text-paper-200">
      <p className="text-paper-100">
        <strong className="text-marigold-300">{t('flow.onBanner')}</strong> {t('flow.holdBefore')} <kbd className="kbd" dir="ltr">Ctrl</kbd> + <kbd className="kbd" dir="ltr">Win</kbd> {t('flow.holdWin')}{' '}
        <kbd className="kbd" dir="ltr">Fn</kbd> {t('flow.holdMac')}
      </p>
      <button type="button" onClick={() => setOpen((o) => !o)} aria-expanded={open}
        className="mt-1 font-semibold text-marigold-300 underline underline-offset-4">
        {open ? t('flow.hideTips') : t('flow.showTips')}
      </button>
      {open && (
        <ul className="mt-2 list-disc space-y-1 pl-5">
          <li>{flowLanguageTip(locale, name, t)}</li>
          <li>{t('flow.tipSave')}</li>
          <li>{t('flow.tipHoldBefore')}<kbd className="kbd" dir="ltr">Ctrl</kbd> + <kbd className="kbd" dir="ltr">Win</kbd> + <kbd className="kbd" dir="ltr">Space</kbd>{t('flow.tipHoldAfter')}</li>
          <li>{t('flow.tipDict')}</li>
          <li>{t('flow.tipVerify')}</li>
        </ul>
      )}
    </div>
  );
}
