import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import { newId } from '../lib/api';
import type { Locale } from '../lib/types';

interface Prefs {
  language: Locale;
  setLanguage: (l: Locale) => void;
  night: boolean;
  setNight: (n: boolean) => void;
  /** Text arriving in the command box comes from Wispr Flow dictation. */
  flow: boolean;
  setFlow: (f: boolean) => void;
  /** One voice session per tab: proposals and their replies belong to it. */
  sessionId: string;
}

const Ctx = createContext<Prefs | null>(null);

function stored<T extends string>(key: string, fallback: T): T {
  try {
    return (localStorage.getItem(key) as T | null) ?? fallback;
  } catch {
    return fallback;
  }
}

export function PrefsProvider({ children }: { children: ReactNode }) {
  const [language, setLanguageState] = useState<Locale>(() => stored<Locale>('pehli.language', 'hi-IN'));
  const [night, setNightState] = useState(() => stored<string>('pehli.night', 'false') === 'true');
  const [flow, setFlowState] = useState(() => stored<string>('pehli.flow', 'false') === 'true');
  const [sessionId] = useState(() => `web-${newId().slice(0, 12)}`);

  useEffect(() => {
    document.documentElement.classList.toggle('night', night);
    document.body.classList.toggle('night', night);
    return () => {
      document.documentElement.classList.remove('night');
      document.body.classList.remove('night');
    };
  }, [night]);

  const value = useMemo<Prefs>(() => ({
    language,
    setLanguage: (l) => {
      localStorage.setItem('pehli.language', l);
      setLanguageState(l);
    },
    night,
    setNight: (n) => {
      localStorage.setItem('pehli.night', String(n));
      setNightState(n);
    },
    flow,
    setFlow: (f) => {
      localStorage.setItem('pehli.flow', String(f));
      setFlowState(f);
    },
    sessionId,
  }), [language, night, flow, sessionId]);

  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function usePrefs(): Prefs {
  const v = useContext(Ctx);
  if (!v) throw new Error('usePrefs outside PrefsProvider');
  return v;
}
