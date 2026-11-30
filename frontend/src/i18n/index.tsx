import { setDateLocale } from '../lib/format';
import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import { ApiError } from '../lib/api';
import { isBP, isRTL, minutesBetween } from '../lib/format';
import type { Locale, ReadingValue } from '../lib/types';
import { enIN, type Catalog, type I18nKey } from './en-IN';
import { usePrefs } from '../app/prefs';

export type { Catalog, I18nKey };
export { enIN };

const loaders = import.meta.glob<{ default: Catalog }>('./locales/*.json');

const cache = new Map<Locale, Catalog>([['en-IN', enIN]]);

export async function loadCatalog(locale: Locale): Promise<Catalog> {
  const hit = cache.get(locale);
  if (hit) return hit;
  const loader = loaders[`./locales/${locale}.json`];
  if (!loader) return enIN;
  const mod = await loader();
  const cat = { ...enIN, ...mod.default };
  cache.set(locale, cat);
  return cat;
}

export function interpolate(template: string, params?: Record<string, string | number>): string {
  if (!params) return template;
  return template.replace(/\{(\w+)\}/g, (_, k: string) => (k in params ? String(params[k]) : `{${k}}`));
}

export interface I18n {
  locale: Locale;
  rtl: boolean;
  catalog: Catalog;
  t: (key: I18nKey, params?: Record<string, string | number>) => string;
  duration: (minutes: number) => string;
  ago: (iso: string | null | undefined, now: string) => string;
  field: (key: string) => string;
  fieldShort: (key: string) => string;
  liquor: (key: string) => string;
  stage: (key: string) => string;
  alert: (code: string) => string;
  dangerSign: (key: string) => string;
  checkIn: (key: string) => string;
  role: (key: string) => string;
  alertStatus: (key: string) => string;
  alertAction: (key: string) => string;
  followUpStatus: (key: string) => string;
  value: (field: string, v: ReadingValue) => string;
  indianCount: (n: number) => string;
  describeError: (err: unknown) => string;
}

const UNITS: Record<string, string> = {
  fhr: 'bpm', pulse: 'bpm', bp: 'mmHg', temperature: '°C', dilation: 'cm', contractions: '/10 min',
  duration: 's', blood_loss: 'ml', birth_weight: 'g', oxytocin: 'IU',
};

function makeI18n(locale: Locale, catalog: Catalog): I18n {
  const t = (key: I18nKey, params?: Record<string, string | number>) => interpolate(catalog[key] ?? enIN[key], params);
  const lookup = (prefix: string, key: string) => {
    const full = `${prefix}.${key}` as I18nKey;
    return full in catalog ? catalog[full] : key;
  };
  const fmtDuration = (minutes: number) => {
    const m = Math.max(0, Math.round(minutes));
    const h = Math.floor(m / 60);
    const rest = m % 60;
    if (h === 0) return `${rest} ${t('time.min')}`;
    // A day or more: days (and hours while under three days), not "264 h".
    if (h >= 24) {
      const d = Math.floor(h / 24);
      const hh = h % 24;
      return d < 3 && hh ? `${d} ${t('time.d')} ${hh} ${t('time.h')}` : `${d} ${t('time.d')}`;
    }
    if (rest === 0) return `${h} ${t('time.h')}`;
    return `${h} ${t('time.h')} ${rest} ${t('time.min')}`;
  };
  const fmtAgo = (iso: string | null | undefined, now: string) => {
    if (!iso) return t('time.never');
    const m = minutesBetween(iso, now);
    if (m < 1) return t('time.justNow');
    return t('time.ago', { duration: fmtDuration(m) });
  };
  const fmtLiquor = (k: string) => lookup('liquor', k);
  const fmtValue = (field: string, v: ReadingValue) => {
    if (isBP(v)) return `${v.systolic}/${v.diastolic} mmHg`;
    if (field === 'liquor' && typeof v === 'string') return fmtLiquor(v);
    const unit = UNITS[field];
    return unit ? `${v} ${unit}` : String(v);
  };
  const fmtIndianCount = (n: number) => {
    if (n >= 1e7) return `${(n / 1e7).toFixed(2)} ${t('time.crore')}`;
    if (n >= 1e5) return `${(n / 1e5).toFixed(2)} ${t('time.lakh')}`;
    return n.toLocaleString('en-IN');
  };
  const fmtError = (err: unknown) => {
    if (err instanceof ApiError) {
      if (err.network) return t('error.network');
      if (err.status === 401) return t('error.unauthorized');
      if (err.status === 403) return err.message || t('error.forbidden');
      if (err.status === 429) return t('error.rateLimited');
      return err.message;
    }
    return err instanceof Error ? err.message : t('error.generic');
  };
  return {
    locale,
    rtl: isRTL(locale),
    catalog,
    t,
    duration: fmtDuration,
    ago: fmtAgo,
    field: (k) => lookup('field', k),
    fieldShort: (k) => lookup('fieldShort', k),
    liquor: fmtLiquor,
    stage: (k) => lookup('stage', k),
    alert: (k) => lookup('alert', k),
    dangerSign: (k) => lookup('danger', k),
    checkIn: (k) => lookup('checkin', k),
    role: (k) => lookup('role', k),
    alertStatus: (k) => lookup('alertStatus', k),
    alertAction: (k) => lookup('alertAction', k),
    followUpStatus: (k) => lookup('followUpStatus', k),
    value: fmtValue,
    indianCount: fmtIndianCount,
    describeError: fmtError,
  };
}

const defaultI18n = makeI18n('en-IN', enIN);
const Ctx = createContext<I18n>(defaultI18n);

export function I18nProvider({ children }: { children: ReactNode }) {
  const { language } = usePrefs();
  const [loaded, setLoaded] = useState<{ locale: Locale; catalog: Catalog }>(() => ({
    locale: language,
    catalog: cache.get(language) ?? enIN,
  }));

  useEffect(() => {
    if (cache.has(language)) return;
    let active = true;
    void loadCatalog(language).then((catalog) => {
      if (active) setLoaded({ locale: language, catalog });
    });
    return () => {
      active = false;
    };
  }, [language]);

  const value = useMemo(() => (setDateLocale(language), makeI18n(language, loaded.locale === language ? loaded.catalog : (cache.get(language) ?? loaded.catalog))), [language, loaded]);
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useI18n(): I18n {
  return useContext(Ctx);
}
