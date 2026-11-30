import clsx from 'clsx';
import { useState, type ReactNode } from 'react';
import { Link, NavLink, Outlet } from 'react-router';
import { Bell, BellOff, Clipboard, Download, Home, Moon, Pulse, Settings, Sun, Users, WifiOff } from '../components/icons';
import { BreathMark, Logo } from '../components/Logo';
import { SiriEdgeGlow } from '../components/SiriEdgeGlow';
import { Button, Dialog, ErrorNote, Field, inputClass } from '../components/ui';
import { useI18n } from '../i18n';
import { ApiError, setToken } from '../lib/api';
import { clock, day, LOCALES } from '../lib/format';
import { useCapabilities, useClock, useConfig, useWard } from '../lib/queries';
import type { Locale } from '../lib/types';
import { usePrefs } from './prefs';
import { useConnection } from './useConnection';
import { useInstallPrompt } from './useInstallPrompt';
import { useSystemNotifications } from './useSystemNotifications';

export function AppLayout() {
  return <Shell />;
}

function Shell() {
  const caps = useCapabilities();
  const ward = useWard();
  const { online, queued, problems } = useConnection();
  const { language, setLanguage, night, setNight } = usePrefs();
  const { t, role } = useI18n();
  const notify = useSystemNotifications(language);
  const installer = useInstallPrompt();
  const unauthorized = caps.error instanceof ApiError && caps.error.status === 401;

  const nav: { to: string; label: string; icon: ReactNode; end?: boolean }[] = [
    { to: '/app', label: t('app.nav.ward'), icon: <Pulse />, end: true },
    { to: '/app/follow-up', label: t('app.nav.followUp'), icon: <Users /> },
    { to: '/app/handover', label: t('app.nav.handover'), icon: <Clipboard /> },
    { to: '/app/system', label: t('app.nav.system'), icon: <Settings /> },
  ];

  return (
    <div className="min-h-dvh bg-paper-100 text-ink dark:bg-plum-950 dark:text-paper-100">
      <a href="#workspace" className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-[60] focus:rounded-full focus:bg-marigold-500 focus:px-4 focus:py-2 focus:text-plum-950">
        {t('app.skipWorkspace')}
      </a>
      <header className="no-print sticky top-0 z-40 border-b border-plum-900/8 bg-paper-50 dark:border-white/10 dark:bg-plum-950">
        <div className="flex h-14 items-center gap-2.5 px-3 sm:px-5">
          <Link to="/" className="shrink-0">
            <span className="text-plum-800 dark:text-paper-50 sm:hidden"><BreathMark size={28} /><span className="sr-only">{t('app.homeAria')}</span></span>
            <span className="hidden sm:inline-flex"><Logo tone={night ? 'light' : 'dark'} /></span>
          </Link>
          <span className="hidden h-5 w-px bg-plum-900/12 dark:bg-white/12 md:block" aria-hidden="true" />
          <div className="hidden min-w-0 flex-col leading-tight md:flex">
            <span className="truncate text-[13px] font-semibold text-plum-900 dark:text-paper-50">{ward.data?.name ?? t('app.labourWard')}</span>
            <span className="text-[11px] text-ink-soft dark:text-paper-400">
              {caps.data ? `${caps.data.actor.initials} · ${role(caps.data.actor.role)}` : '—'}
            </span>
          </div>
          <span className="shrink-0 rounded-full bg-marigold-300 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wider text-plum-950">
            <span className="sm:hidden">{t('app.demoShort')}</span><span className="hidden sm:inline">{t('app.syntheticData')}</span>
          </span>
          <div className="ms-auto flex min-w-0 items-center gap-1.5">
            <ClockControl asOf={ward.data?.asOf} simulated={ward.data?.simulated} />
            {!online && (
              <span className="flex items-center gap-1.5 rounded-full bg-pending-soft px-2.5 py-1 text-xs font-semibold text-pending" role="status">
                <WifiOff size={14} /> {t('app.offline')}{queued ? ` · ${t('app.queued', { n: queued })}` : ''}
              </span>
            )}
            {online && queued > 0 && <span className="rounded-full bg-info-soft px-2.5 py-1 text-xs font-semibold text-info" role="status">{t('app.syncing', { n: queued })}</span>}
            {problems.length > 0 && <span className="rounded-full bg-alert-soft px-2.5 py-1 text-xs font-semibold text-alert" role="status">{t('app.needReview', { n: problems.length })}</span>}
            {installer.available && (
              <button type="button" onClick={() => void installer.install()}
                className="hidden h-9 items-center gap-1.5 rounded-full bg-plum-900 px-3.5 text-sm font-semibold text-paper-50 hover:bg-plum-800 dark:bg-marigold-400 dark:text-plum-950 sm:inline-flex">
                <Download size={15} /> {t('app.installApp')}
              </button>
            )}
            <label className="sr-only" htmlFor="nurse-language">{t('app.nurseLanguage')}</label>
            <select id="nurse-language" value={language} onChange={(e) => setLanguage(e.target.value as Locale)}
              className="h-9 w-[5.5rem] rounded-full border border-plum-900/12 bg-white px-2.5 text-xs font-medium dark:border-white/15 dark:bg-plum-900 sm:w-auto sm:text-sm">
              {LOCALES.map((l) => <option key={l.locale} value={l.locale}>{l.native}</option>)}
            </select>
            {notify.supported && (
              <button type="button" onClick={() => void notify.toggle()} aria-pressed={notify.enabled} disabled={notify.denied}
                aria-label={notify.denied ? t('app.notifyBlocked') : notify.enabled ? t('app.notifyOff') : t('app.notifyOn')}
                title={notify.denied ? t('app.notifyBlockedTitle') : notify.enabled ? t('app.notifyOnTitle') : t('app.notifyOffTitle')}
                className="hidden size-9 place-items-center rounded-full border border-plum-900/12 hover:bg-plum-900/5 disabled:opacity-40 dark:border-white/15 dark:hover:bg-white/5 sm:grid">
                {notify.enabled ? <Bell size={16} /> : <BellOff size={16} />}
              </button>
            )}
            <button type="button" onClick={() => setNight(!night)} aria-pressed={night} aria-label={night ? t('app.dayMode') : t('app.nightMode')}
              className="hidden size-9 place-items-center rounded-full border border-plum-900/12 hover:bg-plum-900/5 dark:border-white/15 dark:hover:bg-white/5 sm:grid">
              {night ? <Sun size={16} /> : <Moon size={16} />}
            </button>
          </div>
        </div>
      </header>

      {caps.data?.openDemo && (
        <p className="no-print border-b border-marigold-400/40 bg-marigold-300/60 px-4 py-1.5 text-center text-sm text-plum-950" role="note">
          {t('app.openDemoBanner')}
        </p>
      )}

      <div className="flex">
        <nav aria-label={t('app.navAria')} className="no-print sticky top-14 hidden h-[calc(100dvh-3.5rem)] w-[74px] shrink-0 flex-col items-center gap-1.5 border-e border-plum-900/10 py-4 dark:border-white/10 lg:flex">
          {nav.map((n) => (
            <NavLink key={n.to} to={n.to} end={n.end}
              className={({ isActive }) => clsx('flex w-[62px] flex-col items-center gap-1 rounded-xl py-2.5 text-[11px] font-medium transition',
                isActive ? 'bg-plum-800 text-paper-50 shadow-sm' : 'text-ink-soft hover:bg-plum-900/5 dark:text-paper-300 dark:hover:bg-white/5')}>
              {n.icon}
              {n.label}
            </NavLink>
          ))}
          <Link to="/" className="mt-auto flex w-[62px] flex-col items-center gap-1 rounded-xl py-2.5 text-[11px] text-ink-soft hover:bg-plum-900/5 dark:text-paper-300">
            <Home /> {t('app.nav.site')}
          </Link>
        </nav>
        <div id="workspace" className="min-w-0 flex-1 pb-24 lg:pb-0">
          <Outlet />
        </div>
      </div>

      <nav aria-label={t('app.navAria')} className="no-print fixed inset-x-0 bottom-0 z-40 grid grid-cols-4 border-t border-plum-900/10 bg-paper-50 dark:border-white/10 dark:bg-plum-950/95 lg:hidden">
        {nav.map((n) => (
          <NavLink key={n.to} to={n.to} end={n.end}
            className={({ isActive }) => clsx('flex min-h-16 flex-col items-center justify-center gap-1 text-[11px] font-medium', isActive ? 'text-plum-800 dark:text-marigold-300' : 'text-ink-soft dark:text-paper-400')}>
            {n.icon}
            {n.label}
          </NavLink>
        ))}
      </nav>

      <SignIn open={unauthorized} />
      <SiriEdgeGlow />
    </div>
  );
}

function ClockControl({ asOf, simulated }: { asOf?: string; simulated?: boolean }) {
  const { t, describeError } = useI18n();
  const config = useConfig();
  const mutate = useClock();
  const [open, setOpen] = useState(false);
  const mode = (config.data?.clockMode as string | undefined) ?? 'paused';
  const timeLabel = asOf ? `${day(asOf)}, ${clock(asOf)} ${t('common.ist')}` : '—';
  return (
    <>
      <button type="button" onClick={() => setOpen(true)}
        className="flex h-9 shrink-0 items-center gap-1.5 rounded-full bg-plum-800 px-3 text-paper-50 hover:bg-plum-700 sm:px-3.5">
        <span className="font-mono text-xs font-semibold tabular-nums sm:text-sm" dir="ltr">{clock(asOf)}</span>
        <span className="sr-only">{t('app.clockAria')}</span>
        {simulated && <span className="rounded-full bg-marigold-400 px-1.5 py-0.5 text-[10px] font-bold uppercase text-plum-950">{mode === 'running' ? t('app.simRunning') : t('app.sim')}</span>}
      </button>
      <Dialog open={open} onClose={() => setOpen(false)} title={t('app.clockTitle')}>
        <p className="text-ink-soft">
          {t('app.clockDesc', { time: timeLabel })}
        </p>
        {mutate.error && <div className="mt-4"><ErrorNote>{describeError(mutate.error)}</ErrorNote></div>}
        <div className="mt-6 grid grid-cols-2 gap-2 sm:grid-cols-4">
          {([[15, t('app.adv15m')], [60, t('app.adv1h')], [240, t('app.adv4h')], [1440, t('app.adv1d')]] as const).map(([m, l]) => (
            <Button key={m} variant="outline" onClick={() => mutate.mutate({ advance: m })} loading={mutate.isPending}>{l}</Button>
          ))}
        </div>
        <div className="mt-3 flex flex-wrap gap-2">
          <Button variant="plum" onClick={() => mutate.mutate({ mode: mode === 'running' ? 'paused' : 'running' })}>
            {mode === 'running' ? t('app.pauseClock') : t('app.runRealTime')}
          </Button>
          <Button variant="danger" onClick={() => {
            if (window.confirm(t('app.resetConfirm'))) mutate.mutate({ reset: true });
          }}>{t('app.resetDemoWard')}</Button>
        </div>
      </Dialog>
    </>
  );
}

function SignIn({ open }: { open: boolean }) {
  const { t } = useI18n();
  const [token, set] = useState('');
  return (
    <Dialog open={open} onClose={() => {}} title={t('app.signInTitle')}>
      <form onSubmit={(e) => {
        e.preventDefault();
        setToken(token.trim());
        location.reload();
      }}>
        <p className="mb-4 text-ink-soft">{t('app.signInDesc')}</p>
        <Field label={t('app.wardToken')}>
          <input className={inputClass} type="password" autoComplete="current-password" value={token} onChange={(e) => set(e.target.value)} required minLength={24} />
        </Field>
        <Button type="submit" size="lg" className="mt-5 w-full">{t('app.signIn')}</Button>
      </form>
    </Dialog>
  );
}
