import { useEffect } from 'react';
import { usePrefs } from './prefs';
import { Check, X } from '../components/icons';
import { Badge, ErrorNote } from '../components/ui';
import { describeError, getToken, setToken } from '../lib/api';
import { indianCount, LOCALES } from '../lib/format';
import { useCapabilities, useConfig, useLanguages, useProviders } from '../lib/queries';

export function SystemPage() {
  const caps = useCapabilities();
  const providers = useProviders();
  const languages = useLanguages();
  const config = useConfig();
  useEffect(() => {
    document.title = 'System · Pehli Saans';
  }, []);
  const rules = (config.data?.rules as Record<string, unknown>[] | undefined) ?? [];
  const { night, setNight } = usePrefs();

  return (
    <div className="mx-auto max-w-5xl space-y-6 p-4 sm:p-6">
      <header>
        <p className="eyebrow text-plum-500 dark:text-marigold-300">System</p>
        <h1 className="font-display text-5xl leading-none text-plum-900 dark:text-paper-50">Ward configuration</h1>
      </header>
      {caps.error && <ErrorNote>{describeError(caps.error)}</ErrorNote>}

      <section className="grid grid-cols-1 gap-4 md:grid-cols-3">
        <Stat label="Signed in as" value={caps.data ? `${caps.data.actor.initials} · ${caps.data.actor.role}` : '—'} />
        <Stat label="API version" value={caps.data?.version ?? '—'} />
        <Stat label="Voice engine" value={providers.data?.status.available ? providers.data.status.provider : 'None (typing mode)'} />
      </section>

      <label className="flex items-center justify-between gap-4 rounded-[22px] bg-white p-5 shadow-sm dark:bg-plum-900">
        <span>
          <span className="block font-semibold">Night shift mode</span>
          <span className="text-sm text-ink-soft dark:text-paper-300">A dark, low-glare display for night shifts.</span>
        </span>
        <input type="checkbox" role="switch" checked={night} onChange={(e) => setNight(e.target.checked)} className="size-6 accent-plum-700" />
      </label>

      {getToken() && (
        <button type="button" className="text-sm underline underline-offset-4" onClick={() => { setToken(null); location.reload(); }}>Sign out of this tab</button>
      )}

      <section className="rounded-[26px] bg-white p-6 shadow-sm dark:bg-plum-900">
        <h2 className="font-display text-3xl text-plum-900 dark:text-paper-50">Languages</h2>
        <p className="mt-1 text-sm text-ink-soft dark:text-paper-300">Every language interprets typed and spoken commands and speaks read-backs, alerts and handover. Spoken commands in a language that has not passed the recorded-speech gate are verified value by value.</p>
        <div className="mt-4 overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead className="text-xs uppercase tracking-wider text-ink-soft dark:text-paper-400">
              <tr><th className="py-2 pr-4">Language</th><th className="py-2 pr-4">Mother tongue of (Census 2011)</th><th className="py-2 pr-4">Typed</th><th className="py-2 pr-4">Spoken</th><th className="py-2 pr-4">Wording reviewed</th></tr>
            </thead>
            <tbody className="divide-y divide-plum-900/5 dark:divide-white/5">
              {languages.data?.map((l) => (
                <tr key={l.locale}>
                  <td className="py-2.5 pr-4"><span lang={l.locale} className="mr-2 font-semibold">{l.native}</span>{l.name}</td>
                  <td className="py-2.5 pr-4 tabular-nums">{indianCount(LOCALES.find((x) => x.locale === l.locale)?.speakers ?? 0)}</td>
                  <td className="py-2.5 pr-4">{l.interpretation ? <Badge tone="ok">Interpreted</Badge> : <Badge tone="neutral" icon={false}>Not available</Badge>}</td>
                  <td className="py-2.5 pr-4">{l.spokenValidated ? <Badge tone="ok">Validated</Badge> : <Badge tone="pending">Verify each value</Badge>}</td>
                  <td className="py-2.5 pr-4">{l.catalogueReviewed ? <Check className="text-ok" /> : <X className="text-ink-soft" />}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      <section className="rounded-[26px] bg-white p-6 shadow-sm dark:bg-plum-900">
        <h2 className="font-display text-3xl text-plum-900 dark:text-paper-50">Clinical profile</h2>
        <p className="mt-1 text-sm text-ink-soft dark:text-paper-300">{String(config.data?.source ?? '')} · {String(config.data?.clinicalValidation ?? '')}</p>
        <ul className="mt-4 grid grid-cols-1 gap-2 md:grid-cols-2">
          {rules.map((r) => (
            <li key={String(r.id)} className="rounded-2xl bg-plum-900/[0.04] px-4 py-3 font-mono text-xs dark:bg-white/5">
              <span className="font-semibold text-plum-700 dark:text-marigold-300">{String(r.id)}</span> {JSON.stringify({ ...r, id: undefined }).replace(/[{}"]/g, '').replace(/,/g, ' · ')}
            </li>
          ))}
        </ul>
      </section>
    </div>
  );
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-[22px] bg-white p-5 shadow-sm dark:bg-plum-900">
      <p className="text-sm text-ink-soft dark:text-paper-300">{label}</p>
      <p className="mt-1 text-xl font-semibold">{value}</p>
    </div>
  );
}
