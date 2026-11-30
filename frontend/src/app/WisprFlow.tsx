import { useState } from 'react';
import { useI18n } from '../i18n';

/** Provider recorded on every reading dictated through Wispr Flow. */
export const FLOW_PROVIDER = 'wispr-flow';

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

/**
 * Wispr Flow inside the app [BFR-LNG-19]: hold Option (or Fn, where the
 * browser reports it) or the mic, speak, let go. The clip goes to the Wispr
 * Flow API through the ward server, in the language chosen at the top; no
 * desktop app or Flow settings are involved.
 */
export function FlowHelp({ name, engine }: { name: string; engine: 'wispr' | 'local' | 'desktop' }) {
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  // Windows and Linux keyboards say Alt where a Mac says Option.
  const mac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent);
  return (
    <div className="mt-2.5 rounded-xl border border-marigold-400/35 bg-white/5 p-2.5 text-xs leading-relaxed text-paper-200">
      {engine === 'desktop' ? (
        <p className="text-paper-100">
          <strong className="text-marigold-300">{t('flow.onBanner')}</strong> {t('flow.tipEngineDesktop')}
        </p>
      ) : (
        <>
          <p className="text-paper-100">
            <strong className="text-marigold-300">{t('flow.onBanner')}</strong> {t('flow.holdBefore')}{' '}
            <kbd className="kbd" dir="ltr">{mac ? '⌥ Option' : 'Alt'}</kbd> {t('flow.holdWin')} <kbd className="kbd" dir="ltr">Fn</kbd>
            {t('flow.holdMac')}
          </p>
          <p className={engine === 'wispr' ? 'mt-1 text-paper-200' : 'mt-1 text-marigold-200'}>
            {engine === 'wispr' ? t('flow.tipEngineFlow') : t('flow.tipEngineLocal')}
          </p>
        </>
      )}
      <button type="button" onClick={() => setOpen((o) => !o)} aria-expanded={open}
        className="mt-1 font-semibold text-marigold-300 underline underline-offset-4">
        {open ? t('flow.hideTips') : t('flow.showTips')}
      </button>
      {open && (
        <ul className="mt-2 list-disc space-y-1 pl-4">
          <li>{t('flow.langAuto', { name })}</li>
          <li>{t('flow.tipSave')}</li>
          <li>{t('flow.tipDict')}</li>
          <li>{t('flow.tipVerify')}</li>
        </ul>
      )}
    </div>
  );
}
