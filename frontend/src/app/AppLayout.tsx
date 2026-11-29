import clsx from 'clsx';
import { useState, type ReactNode } from 'react';
import { Link, NavLink, Outlet } from 'react-router';
import { Bell, BellOff, Clipboard, Home, Moon, Pulse, Settings, Sun, Users, WifiOff } from '../components/icons';
import { BreathMark, Logo } from '../components/Logo';
import { Button, Dialog, ErrorNote, Field, inputClass } from '../components/ui';
import { ApiError, describeError, setToken } from '../lib/api';
import { clock, day, LOCALES } from '../lib/format';
import { useCapabilities, useClock, useConfig, useWard } from '../lib/queries';
import type { Locale } from '../lib/types';
import { PrefsProvider, usePrefs } from './prefs';
import { useConnection } from './useConnection';
import { useSystemNotifications } from './useSystemNotifications';

export function AppLayout() {
  return (
    <PrefsProvider>
      <Shell />
    </PrefsProvider>
  );
}

const NAV: { to: string; label: string; icon: ReactNode; end?: boolean }[] = [
  { to: '/app', label: 'Ward', icon: <Pulse />, end: true },
  { to: '/app/follow-up', label: 'Follow-up', icon: <Users /> },
  { to: '/app/handover', label: 'Handover', icon: <Clipboard /> },
  { to: '/app/system', label: 'System', icon: <Settings /> },
];

function Shell() {
  const caps = useCapabilities();
  const ward = useWard();
  const { online, queued, problems } = useConnection();
  const { language, setLanguage, night, setNight } = usePrefs();
  const notify = useSystemNotifications(language);
  const unauthorized = caps.error instanceof ApiError && caps.error.status === 401;

  return (
    <div className="min-h-dvh bg-paper-100 text-ink dark:bg-plum-950 dark:text-paper-100">
      <a href="#workspace" className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-[60] focus:rounded-full focus:bg-marigold-500 focus:px-4 focus:py-2 focus:text-plum-950">
        Skip to workspace
      </a>
      <header className="no-print sticky top-0 z-40 border-b border-plum-900/10 bg-paper-50/90 backdrop-blur-xl dark:border-white/10 dark:bg-plum-950/90">
        <div className="flex h-16 items-center gap-3 px-4 sm:px-6">
          <Link to="/" className="shrink-0">
            <span className="text-plum-800 dark:text-paper-50 sm:hidden"><BreathMark size={30} /><span className="sr-only">Pehli Saans home</span></span>
            <span className="hidden sm:inline-flex"><Logo tone={night ? 'light' : 'dark'} /></span>
          </Link>
          <div className="ml-2 hidden min-w-0 flex-col leading-tight md:flex">
            <span className="truncate text-sm font-semibold text-plum-900 dark:text-paper-50">{ward.data?.name ?? 'Labour ward'}</span>
            <span className="text-xs text-ink-soft dark:text-paper-400">
              {caps.data ? `${caps.data.actor.initials} · ${caps.data.actor.role}` : '—'}
            </span>
          </div>
          <span className="ml-1 shrink-0 rounded-full bg-marigold-300 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wider text-plum-950">
            <span className="sm:hidden">Demo</span><span className="hidden sm:inline">Synthetic data</span>
          </span>
          <div className="ml-auto flex min-w-0 items-center gap-1.5 sm:gap-2">
            <ClockControl asOf={ward.data?.asOf} simulated={ward.data?.simulated} />
            {!online && (
              <span className="flex items-center gap-1.5 rounded-full bg-pending-soft px-3 py-1.5 text-xs font-semibold text-pending" role="status">
                <WifiOff size={14} /> Offline{queued ? ` · ${queued} queued` : ''}
              </span>
            )}
            {online && queued > 0 && <span className="rounded-full bg-info-soft px-3 py-1.5 text-xs font-semibold text-info" role="status">Syncing {queued}</span>}
            {problems.length > 0 && <span className="rounded-full bg-alert-soft px-3 py-1.5 text-xs font-semibold text-alert" role="status">{problems.length} need review</span>}
            <label className="sr-only" htmlFor="nurse-language">Nurse language</label>
            <select id="nurse-language" value={language} onChange={(e) => setLanguage(e.target.value as Locale)}
              className="h-10 w-[5.5rem] rounded-full border border-plum-900/15 bg-white px-3 text-sm dark:border-white/15 dark:bg-plum-900 sm:w-auto">
              {LOCALES.map((l) => <option key={l.locale} value={l.locale}>{l.native}</option>)}
            </select>
            {notify.supported && (
              <button type="button" onClick={() => void notify.toggle()} aria-pressed={notify.enabled} disabled={notify.denied}
                aria-label={notify.denied ? 'System notifications are blocked in this browser' : notify.enabled ? 'Turn off system notifications' : 'Notify me of new alerts when this tab is in the background'}
                title={notify.denied ? 'Blocked in browser settings' : notify.enabled ? 'Alerts also notify when this tab is hidden' : 'Notify when hidden'}
                className="hidden size-10 place-items-center rounded-full border border-plum-900/15 hover:bg-plum-900/5 disabled:opacity-40 dark:border-white/15 dark:hover:bg-white/5 sm:grid">
                {notify.enabled ? <Bell size={18} /> : <BellOff size={18} />}
              </button>
            )}
            <button type="button" onClick={() => setNight(!night)} aria-pressed={night} aria-label={night ? 'Day mode' : 'Night shift mode'}
              className="hidden size-10 place-items-center rounded-full border border-plum-900/15 hover:bg-plum-900/5 dark:border-white/15 dark:hover:bg-white/5 sm:grid">
              {night ? <Sun size={18} /> : <Moon size={18} />}
            </button>
          </div>
        </div>
      </header>

      {caps.data?.openDemo && (
        <p className="no-print border-b border-marigold-400/40 bg-marigold-300/60 px-4 py-2 text-center text-sm text-plum-950" role="note">
          Public demo: one shared ward with synthetic patients. Anyone with the link can change it; use the clock button to reset it.
        </p>
      )}

      <div className="flex">
        <nav aria-label="Ward app" className="no-print sticky top-16 hidden h-[calc(100dvh-4rem)] w-[88px] shrink-0 flex-col items-center gap-2 border-r border-plum-900/10 py-6 dark:border-white/10 lg:flex">
          {NAV.map((n) => (
            <NavLink key={n.to} to={n.to} end={n.end}
              className={({ isActive }) => clsx('flex w-[72px] flex-col items-center gap-1.5 rounded-2xl py-3 text-[11px] font-medium transition',
                isActive ? 'bg-plum-800 text-paper-50' : 'text-ink-soft hover:bg-plum-900/5 dark:text-paper-300 dark:hover:bg-white/5')}>
              {n.icon}
              {n.label}
            </NavLink>
          ))}
          <Link to="/" className="mt-auto flex w-[72px] flex-col items-center gap-1.5 rounded-2xl py-3 text-[11px] text-ink-soft hover:bg-plum-900/5 dark:text-paper-300">
            <Home /> Site
          </Link>
        </nav>
        <div id="workspace" className="min-w-0 flex-1 pb-24 lg:pb-0">
          <Outlet />
        </div>
      </div>

      <nav aria-label="Ward app" className="no-print fixed inset-x-0 bottom-0 z-40 grid grid-cols-4 border-t border-plum-900/10 bg-paper-50/95 backdrop-blur dark:border-white/10 dark:bg-plum-950/95 lg:hidden">
        {NAV.map((n) => (
          <NavLink key={n.to} to={n.to} end={n.end}
            className={({ isActive }) => clsx('flex min-h-16 flex-col items-center justify-center gap-1 text-[11px] font-medium', isActive ? 'text-plum-800 dark:text-marigold-300' : 'text-ink-soft dark:text-paper-400')}>
            {n.icon}
            {n.label}
          </NavLink>
        ))}
      </nav>

      <SignIn open={unauthorized} />
    </div>
  );
}

function ClockControl({ asOf, simulated }: { asOf?: string; simulated?: boolean }) {
  const config = useConfig();
  const mutate = useClock();
  const [open, setOpen] = useState(false);
  const mode = (config.data?.clockMode as string | undefined) ?? 'paused';
  return (
    <>
      <button type="button" onClick={() => setOpen(true)}
        className="flex h-10 shrink-0 items-center gap-2 rounded-full bg-plum-800 px-3 text-paper-50 hover:bg-plum-700 sm:px-4">
        <span className="font-mono text-sm font-semibold tabular-nums">{clock(asOf)}</span>
        <span className="sr-only">, ward clock and demo controls</span>
        {simulated && <span className="rounded-full bg-marigold-400 px-1.5 py-0.5 text-[10px] font-bold uppercase text-plum-950">{mode === 'running' ? 'Sim ▶' : 'Sim'}</span>}
      </button>
      <Dialog open={open} onClose={() => setOpen(false)} title="Ward clock">
        <p className="text-ink-soft">
          The demonstration ward runs on a simulated clock ({asOf ? `${day(asOf)}, ${clock(asOf)} IST` : '—'}). Move it forward to
          see reminders fall due, the Sentinel count down and follow-up check-ins begin.
        </p>
        {mutate.error && <div className="mt-4"><ErrorNote>{describeError(mutate.error)}</ErrorNote></div>}
        <div className="mt-6 grid grid-cols-2 gap-2 sm:grid-cols-4">
          {[[15, '+15 min'], [60, '+1 hour'], [240, '+4 hours'], [1440, '+1 day']].map(([m, l]) => (
            <Button key={m} variant="outline" onClick={() => mutate.mutate({ advance: m as number })} loading={mutate.isPending}>{l}</Button>
          ))}
        </div>
        <div className="mt-3 flex flex-wrap gap-2">
          <Button variant="plum" onClick={() => mutate.mutate({ mode: mode === 'running' ? 'paused' : 'running' })}>
            {mode === 'running' ? 'Pause clock' : 'Run in real time'}
          </Button>
          <Button variant="danger" onClick={() => {
            if (window.confirm('Reset the demonstration ward? The current ward is backed up first.')) mutate.mutate({ reset: true });
          }}>Reset demo ward</Button>
        </div>
      </Dialog>
    </>
  );
}

function SignIn({ open }: { open: boolean }) {
  const [token, set] = useState('');
  return (
    <Dialog open={open} onClose={() => {}} title="Sign in to the ward">
      <form onSubmit={(e) => {
        e.preventDefault();
        setToken(token.trim());
        location.reload();
      }}>
        <p className="mb-4 text-ink-soft">This server requires a ward token. Ask the ward administrator for your nurse, reviewer or observer token.</p>
        <Field label="Ward token">
          <input className={inputClass} type="password" autoComplete="current-password" value={token} onChange={(e) => set(e.target.value)} required minLength={24} />
        </Field>
        <Button type="submit" size="lg" className="mt-5 w-full">Sign in</Button>
      </form>
    </Dialog>
  );
}
