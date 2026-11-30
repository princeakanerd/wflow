import { useEffect, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { Check, X } from '../components/icons';
import { Badge, ErrorNote } from '../components/ui';
import { useI18n } from '../i18n';
import { getToken, request, setToken } from '../lib/api';
import { LOCALES } from '../lib/format';
import { useCapabilities, useConfig, useLanguages, useProviders, useSettings } from '../lib/queries';
import { usePrefs } from './prefs';

export function SystemPage() {
  const { t, role, indianCount, field, liquor, describeError } = useI18n();
  const caps = useCapabilities();
  const providers = useProviders();
  const languages = useLanguages();
  const config = useConfig();
  useEffect(() => {
    document.title = t('system.docTitle');
  }, [t]);
  const rules = (config.data?.rules as Record<string, unknown>[] | undefined) ?? [];
  const { night, setNight } = usePrefs();

  return (
    <div className="mx-auto max-w-5xl space-y-6 p-4 sm:p-6">
      <header>
        <p className="eyebrow text-plum-500 dark:text-marigold-300">{t('system.eyebrow')}</p>
        <h1 className="font-display text-5xl leading-none text-plum-900 dark:text-paper-50">{t('system.heading')}</h1>
      </header>
      {caps.error && <ErrorNote>{describeError(caps.error)}</ErrorNote>}

      <section className="grid grid-cols-1 gap-4 md:grid-cols-3">
        <Stat label={t('system.signedInAs')} value={caps.data ? `${caps.data.actor.initials} · ${role(caps.data.actor.role)}` : '—'} />
        <Stat label={t('system.apiVersion')} value={caps.data?.version ?? '—'} />
        <Stat label={t('system.voiceEngine')} value={providers.data?.status.providers?.length
          ? ['stt', 'tts'].map((c) => providers.data!.status.providers!.filter((p) => p.capability === c).map((p) => p.name).join(', ')).filter(Boolean).join(' · ')
          : t('system.noneTypingMode')} />
      </section>

      <label className="flex items-center justify-between gap-4 rounded-[22px] bg-white p-5 shadow-sm dark:bg-plum-900">
        <span>
          <span className="block font-semibold">{t('system.nightShiftMode')}</span>
          <span className="text-sm text-ink-soft dark:text-paper-300">{t('system.nightShiftDesc')}</span>
        </span>
        <input type="checkbox" role="switch" checked={night} onChange={(e) => setNight(e.target.checked)} className="size-6 accent-plum-700" />
      </label>

      <Connections />

      {getToken() && (
        <button type="button" className="text-sm underline underline-offset-4" onClick={() => { setToken(null); location.reload(); }}>{t('system.signOutTab')}</button>
      )}

      <section className="rounded-[26px] bg-white p-6 shadow-sm dark:bg-plum-900">
        <h2 className="font-display text-3xl text-plum-900 dark:text-paper-50">{t('system.languagesTitle')}</h2>
        <p className="mt-1 text-sm text-ink-soft dark:text-paper-300">{t('system.languagesDesc')}</p>
        <div className="mt-4 overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead className="text-xs uppercase tracking-wider text-ink-soft dark:text-paper-400">
              <tr>
                <th className="py-2 pr-4">{t('system.colLanguage')}</th>
                <th className="py-2 pr-4">{t('system.colMotherTongue')}</th>
                <th className="py-2 pr-4">{t('system.colTyped')}</th>
                <th className="py-2 pr-4">{t('system.colSpoken')}</th>
                <th className="py-2 pr-4">{t('system.colReviewed')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-plum-900/5 dark:divide-white/5">
              {languages.data?.map((l) => (
                <tr key={l.locale}>
                  <td className="py-2.5 pr-4"><span lang={l.locale} className="mr-2 font-semibold">{l.native}</span>{l.name}</td>
                  <td className="py-2.5 pr-4 tabular-nums">{indianCount(LOCALES.find((x) => x.locale === l.locale)?.speakers ?? 0)}</td>
                  <td className="py-2.5 pr-4">{l.interpretation ? <Badge tone="ok">{t('system.interpreted')}</Badge> : <Badge tone="neutral" icon={false}>{t('system.notAvailable')}</Badge>}</td>
                  <td className="py-2.5 pr-4">{l.spokenValidated ? <Badge tone="ok">{t('system.validated')}</Badge> : <Badge tone="pending">{t('system.verifyEach')}</Badge>}</td>
                  <td className="py-2.5 pr-4">{l.catalogueReviewed ? <Check className="text-ok" /> : <X className="text-ink-soft" />}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      <section className="rounded-[26px] bg-white p-6 shadow-sm dark:bg-plum-900">
        <h2 className="font-display text-3xl text-plum-900 dark:text-paper-50">{t('system.clinicalProfile')}</h2>
        <p className="mt-1 text-sm text-ink-soft dark:text-paper-300">{t('system.profileNote')}</p>
        <ul className="mt-4 grid grid-cols-1 gap-2 md:grid-cols-2">
          {rules.map((r) => (
            <li key={String(r.id)} className="flex items-baseline justify-between gap-3 rounded-2xl bg-plum-900/[0.04] px-4 py-3 text-sm dark:bg-white/5">
              <span className="font-semibold text-plum-800 dark:text-marigold-300">{field(String(r.field ?? r.id))}</span>
              <span className="font-mono text-xs tabular-nums text-ink-soft dark:text-paper-300" dir="ltr">{ruleSummary(r, liquor)}</span>
            </li>
          ))}
        </ul>
      </section>
    </div>
  );
}

/** A rule's thresholds without its JSON: "▲ ≥160 · ▼ <110 bpm". */
function ruleSummary(r: Record<string, unknown>, liquor: (k: string) => string): string {
  const sym = (v: unknown) => String(v).replace('>=', '≥').replace('<=', '≤');
  const unit = r.unit ? ` ${String(r.unit)}` : '';
  const parts: string[] = [];
  if (r.high !== undefined) parts.push(`▲ ${sym(r.high)}`);
  if (r.low !== undefined) parts.push(`▼ ${sym(r.low)}`);
  if (r.systolicHigh !== undefined) parts.push(`▲ ${sym(r.systolicHigh)}/${sym(r.diastolicHigh)}`);
  if (r.systolicLow !== undefined) parts.push(`▼ ${sym(r.systolicLow)}`);
  if (r.flags) parts.push((r.flags as string[]).map(liquor).join(', '));
  if (r.nulliparousMinutes !== undefined) parts.push(`${String(r.nulliparousMinutes)} / ${String(r.multiparousMinutes)} min`);
  if (r.lagMinutes && typeof r.lagMinutes === 'object') {
    parts.push(Object.entries(r.lagMinutes as Record<string, number>).map(([cm, m]) => `${cm}cm ${m}′`).join(' · '));
  }
  return parts.join(' · ') + unit;
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-[22px] bg-white p-5 shadow-sm dark:bg-plum-900">
      <p className="text-sm text-ink-soft dark:text-paper-300">{label}</p>
      <p className="mt-1 text-xl font-semibold">{value}</p>
    </div>
  );
}

/** Keys for Wispr Flow and the follow-up assistant, set from the app. The
 * server keeps them; they are never shown again. */
function Connections() {
  const { t, describeError } = useI18n();
  const settings = useSettings();
  const qc = useQueryClient();
  const [wispr, setWispr] = useState('');
  const [llmUrl, setLlmUrl] = useState('');
  const [llmModel, setLlmModel] = useState('');
  const [note, setNote] = useState<string | null>(null);
  const save = async (body: Record<string, string>) => {
    setNote(null);
    try {
      await request('/settings', { method: 'PUT', body });
      await qc.invalidateQueries({ queryKey: ['settings'] });
      setNote(t('settings.saved'));
      setWispr('');
    } catch (e) {
      setNote(describeError(e));
    }
  };
  const state = (on?: boolean) => <Badge tone={on ? 'ok' : 'pending'}>{on ? t('settings.configured') : t('settings.notConfigured')}</Badge>;
  const input = 'h-11 w-full rounded-xl border border-plum-900/15 bg-white px-3 text-sm dark:border-white/15 dark:bg-plum-950';
  return (
    <section aria-label={t('settings.title')} className="rounded-[26px] bg-white p-6 shadow-sm dark:bg-plum-900">
      <h2 className="font-display text-3xl text-plum-900 dark:text-paper-50">{t('settings.title')}</h2>
      <div className="mt-4 grid grid-cols-1 gap-6 md:grid-cols-2">
        <form className="space-y-2" onSubmit={(e) => { e.preventDefault(); void save({ wisprKey: wispr }); }}>
          <p className="flex items-center gap-2 font-semibold">{t('settings.wisprTitle')} {state(settings.data?.wisprConfigured)}</p>
          <p className="text-sm text-ink-soft dark:text-paper-300">{t('settings.wisprHelp')}</p>
          <label className="sr-only" htmlFor="wispr-key">{t('settings.keyLabel')}</label>
          <input id="wispr-key" type="password" autoComplete="off" value={wispr} onChange={(e) => setWispr(e.target.value)} placeholder={t('settings.keyLabel')} className={input} />
          <div className="flex gap-2">
            <button type="submit" disabled={!wispr.trim()} className="h-10 rounded-full bg-plum-800 px-5 text-sm font-semibold text-paper-50 disabled:opacity-40">{t('settings.save')}</button>
            {settings.data?.wisprConfigured && <button type="button" onClick={() => void save({ wisprKey: '' })} className="h-10 rounded-full px-4 text-sm underline">{t('settings.clear')}</button>}
          </div>
        </form>
        <form className="space-y-2" onSubmit={(e) => { e.preventDefault(); void save({ llmUrl, llmModel }); }}>
          <p className="flex items-center gap-2 font-semibold">{t('settings.llmTitle')} {state(settings.data?.llmConfigured)}</p>
          <p className="text-sm text-ink-soft dark:text-paper-300">{t('settings.llmHelp')}</p>
          <label className="sr-only" htmlFor="llm-url">{t('settings.llmUrl')}</label>
          <input id="llm-url" value={llmUrl} onChange={(e) => setLlmUrl(e.target.value)} placeholder={t('settings.llmUrl')} className={input} dir="ltr" />
          <label className="sr-only" htmlFor="llm-model">{t('settings.llmModel')}</label>
          <input id="llm-model" value={llmModel} onChange={(e) => setLlmModel(e.target.value)} placeholder={settings.data?.llmModel || t('settings.llmModel')} className={input} dir="ltr" />
          <div className="flex gap-2">
            <button type="submit" disabled={!llmUrl.trim()} className="h-10 rounded-full bg-plum-800 px-5 text-sm font-semibold text-paper-50 disabled:opacity-40">{t('settings.save')}</button>
            {settings.data?.llmConfigured && <button type="button" onClick={() => void save({ llmUrl: '', llmModel: '' })} className="h-10 rounded-full px-4 text-sm underline">{t('settings.clear')}</button>}
          </div>
        </form>
      </div>
      {note && <p className="mt-3 text-sm" role="status">{note}</p>}
    </section>
  );
}
