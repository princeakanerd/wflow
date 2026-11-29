import clsx from 'clsx';
import { useEffect, useState } from 'react';
import { Link, Outlet } from 'react-router';
import { usePrefs } from '../app/prefs';
import { ArrowRight, X } from '../components/icons';
import { BreathMark, Logo } from '../components/Logo';
import { useI18n } from '../i18n';
import { LOCALES } from '../lib/format';
import type { Locale } from '../lib/types';
import { Preloader } from './Preloader';

export function SiteLayout() {
  const { language, setLanguage } = usePrefs();
  const { t } = useI18n();
  const [scrolled, setScrolled] = useState(false);
  const [menu, setMenu] = useState(false);

  const nav = [
    { href: '#how', label: t('site.nav.how') },
    { href: '#sentinel', label: t('site.nav.sentinel') },
    { href: '#follow-up', label: t('site.nav.followUp') },
    { href: '#interop', label: t('site.nav.interop') },
    { href: '#safety', label: t('site.nav.safety') },
    { href: '#faq', label: t('site.nav.faq') },
  ];

  useEffect(() => {
    document.title = t('site.title');
  }, [t]);

  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 40);
    onScroll();
    window.addEventListener('scroll', onScroll, { passive: true });
    return () => window.removeEventListener('scroll', onScroll);
  }, []);

  return (
    <>
      <Preloader />
      <a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-[60] focus:rounded-full focus:bg-marigold-500 focus:px-4 focus:py-2 focus:text-plum-950">
        {t('site.skipContent')}
      </a>
      <header className={clsx('fixed inset-x-0 top-0 z-50 transition-all duration-500',
        scrolled ? 'border-b border-plum-900/10 bg-paper-50/85 py-3 backdrop-blur-xl' : 'py-5')}>
        <div className="mx-auto flex max-w-[1320px] items-center justify-between gap-4 px-5 sm:px-8">
          <Link to="/"><Logo tone={scrolled ? 'dark' : 'light'} /></Link>
          <nav aria-label={t('site.sectionsAria')} className="hidden items-center gap-1 lg:flex">
            {nav.map((n) => (
              <a key={n.href} href={n.href}
                className={clsx('rounded-full px-3.5 py-2 text-sm transition-colors',
                  scrolled ? 'text-ink-soft hover:bg-plum-900/5 hover:text-plum-900' : 'text-paper-200 hover:bg-white/10 hover:text-white')}>
                {n.label}
              </a>
            ))}
          </nav>
          <div className="flex items-center gap-2">
            <label className="sr-only" htmlFor="site-language">{t('site.languageLabel')}</label>
            <select
              id="site-language"
              value={language}
              onChange={(e) => setLanguage(e.target.value as Locale)}
              className={clsx(
                'h-10 w-[5.5rem] rounded-full border px-3 text-sm transition sm:h-11 sm:w-auto',
                scrolled
                  ? 'border-plum-900/15 bg-white text-plum-900'
                  : 'border-white/20 bg-plum-900/80 text-paper-50',
              )}
            >
              {LOCALES.map((l) => (
                <option key={l.locale} value={l.locale} className="bg-white text-plum-950">{l.native}</option>
              ))}
            </select>
            <Link to="/app" className="hidden h-11 items-center gap-2 rounded-full bg-marigold-500 px-5 text-sm font-semibold text-plum-950 transition hover:bg-marigold-400 sm:inline-flex">
              {t('site.openWard')} <ArrowRight size={16} />
            </Link>
            <button type="button" onClick={() => setMenu(true)} aria-label={t('site.openMenu')} aria-expanded={menu}
              className={clsx('grid size-11 place-items-center rounded-full lg:hidden', scrolled ? 'text-plum-900' : 'text-paper-50')}>
              <span className="flex w-5 flex-col gap-1.5"><span className="h-0.5 bg-current" /><span className="h-0.5 bg-current" /></span>
            </button>
          </div>
        </div>
      </header>

      {menu && (
        <div className="fixed inset-0 z-[70] bg-plum-950 px-6 pt-6 text-paper-50 lg:hidden" role="dialog" aria-modal="true" aria-label={t('site.menuAria')}>
          <div className="flex items-center justify-between">
            <Logo tone="light" />
            <button type="button" onClick={() => setMenu(false)} aria-label={t('site.closeMenu')} className="grid size-11 place-items-center rounded-full hover:bg-white/10"><X /></button>
          </div>
          <nav className="mt-12 flex flex-col gap-2" aria-label={t('site.sectionsAria')}>
            {nav.map((n) => (
              <a key={n.href} href={n.href} onClick={() => setMenu(false)} className="font-display text-4xl leading-tight">{n.label}</a>
            ))}
          </nav>
          <div className="mt-8">
            <label className="mb-2 block text-xs uppercase tracking-wider text-paper-300" htmlFor="mobile-site-language">{t('site.languageLabel')}</label>
            <select
              id="mobile-site-language"
              value={language}
              onChange={(e) => setLanguage(e.target.value as Locale)}
              className="h-12 w-full max-w-xs rounded-full border border-white/20 bg-plum-900 px-4 text-base text-paper-50"
            >
              {LOCALES.map((l) => (
                <option key={l.locale} value={l.locale} className="bg-white text-plum-950">{l.native} · {l.name}</option>
              ))}
            </select>
          </div>
          <Link to="/app" className="mt-8 inline-flex h-14 items-center gap-2 rounded-full bg-marigold-500 px-7 font-semibold text-plum-950">
            {t('site.openWard')} <ArrowRight size={18} />
          </Link>
        </div>
      )}

      {/* A vertical tab on the edge, always one step from the product. */}
      <Link to="/app" className="group fixed right-0 top-1/2 z-40 hidden -translate-y-1/2 xl:block" aria-label={t('site.openWardAria')}>
        <span className="flex flex-col items-center gap-3 rounded-l-2xl bg-paper-50 px-3 py-5 text-plum-900 shadow-xl transition group-hover:bg-marigold-400">
          <span className="size-2 rounded-full bg-marigold-500 group-hover:bg-plum-900" />
          <span className="eyebrow [writing-mode:vertical-rl]">{t('site.openWard')}</span>
        </span>
      </Link>

      <main id="main">
        <Outlet />
      </main>

      <footer className="relative overflow-hidden bg-plum-950 text-paper-200">
        <div className="mx-auto grid grid-cols-1 max-w-[1320px] gap-12 px-5 pb-10 pt-20 sm:px-8 lg:grid-cols-[1.4fr_1fr_1fr_1fr]">
          <div>
            <Logo tone="light" />
            <p className="mt-5 max-w-sm text-sm leading-relaxed text-paper-300">
              {t('site.footerDesc')}
            </p>
          </div>
          <FooterCol title={t('site.footer.product')} links={[
            [t('site.nav.how'), '#how'],
            [t('site.footer.labourSentinel'), '#sentinel'],
            [t('site.footer.postpartumFollowUp'), '#follow-up'],
            [t('site.nav.interop'), '#interop'],
          ]} />
          <FooterCol title={t('site.footer.trust')} links={[
            [t('site.footer.safetyPrinciples'), '#safety'],
            [t('site.footer.architecture'), '#architecture'],
            [t('site.footer.pilotPlan'), '#pilot'],
            [t('site.nav.faq'), '#faq'],
          ]} />
          <FooterCol title={t('site.footer.tryIt')} links={[
            [t('site.openWard'), '/app'],
            [t('site.footer.followUpConsole'), '/app/follow-up'],
            [t('site.footer.shiftHandover'), '/app/handover'],
            [t('site.footer.apiContract'), '/openapi.json'],
          ]} />
        </div>
        <div className="mx-auto flex max-w-[1320px] flex-col gap-3 border-t border-white/10 px-5 py-6 text-xs text-paper-400 sm:flex-row sm:items-center sm:justify-between sm:px-8">
          <p>{t('site.footer.disclaimer')}</p>
          <p className="flex items-center gap-2"><BreathMark size={18} /> {t('brand.name')} · v2.7</p>
        </div>
        <div aria-hidden="true" data-text="पहली साँस" className="watermark pointer-events-none -mb-[0.18em] select-none text-center font-deva text-[22vw] leading-none text-white/[0.035]" />
      </footer>
    </>
  );
}

function FooterCol({ title, links }: { title: string; links: [string, string][] }) {
  return (
    <div>
      <p className="eyebrow text-marigold-400">{title}</p>
      <ul className="mt-4 space-y-2.5 text-sm">
        {links.map(([label, href]) => (
          <li key={href}>
            {href.startsWith('/app') ? (
              <Link to={href} className="hover:text-white">{label}</Link>
            ) : (
              <a href={href} className="hover:text-white">{label}</a>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}
