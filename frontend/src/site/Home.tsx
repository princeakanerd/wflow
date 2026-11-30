import { animate, useInView, useReducedMotion } from 'motion/react';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { Link } from 'react-router';
import { ArrowRight, Check, Globe, Heart, Phone, Shield, Speaker, Users } from '../components/icons';
import { useI18n } from '../i18n';
import { LOCALES } from '../lib/format';
import { Features } from './Features';
import { Hero } from './Hero';
import { Opening } from './Opening';
import { HowItWorks } from './HowItWorks';
import { People } from './People';
import { Reveal } from './Reveal';
import { FollowUpSpotlight, InteropSpotlight, SentinelSpotlight } from './Spotlights';

export function Home() {
  return (
    <>
      <Opening />
      <Hero />
      <People />
      <Stats />
      <Problem />
      <HowItWorks />
      <Features />
      <SentinelSpotlight />
      <FollowUpSpotlight />
      <InteropSpotlight />
      <Languages />
      <Safety />
      <Architecture />
      <Pilot />
      <FAQ />
      <FinalCTA />
    </>
  );
}

function CountUp({ to, decimals = 0, suffix = '' }: { to: number; decimals?: number; suffix?: string }) {
  const ref = useRef<HTMLSpanElement>(null);
  const inView = useInView(ref, { once: true, margin: '-10%' });
  const reduce = useReducedMotion();
  const [v, setV] = useState(reduce ? to : 0);
  useEffect(() => {
    if (!inView || reduce) return;
    const c = animate(0, to, { duration: 1.6, ease: [0.22, 1, 0.36, 1], onUpdate: setV });
    return () => c.stop();
  }, [inView, to, reduce]);
  return <span ref={ref}>{v.toFixed(decimals)}{suffix}</span>;
}

function Stats() {
  const { t } = useI18n();
  const stats: { value: ReactNode; label: string; source: string; href: string }[] = [
    { value: <CountUp to={6} suffix="%" />, label: t('stats.1.label'),
      source: 'Chaturvedi et al., BMJ Open, 2015', href: 'https://doi.org/10.1136/bmjopen-2014-006211' },
    { value: <CountUp to={90.6} decimals={1} suffix="%" />, label: t('stats.2.label'),
      source: 'NFHS-6 (2023-24), MoHFW, 2026', href: 'https://www.pib.gov.in/PressReleasePage.aspx?PRID=2266600' },
    { value: <CountUp to={46} suffix="%" />, label: t('stats.3.label'),
      source: 'UN IGME, Standing Up for Stillbirth, 2024', href: 'https://data.unicef.org/resources/standing-up-for-stillbirth-report/' },
    { value: <CountUp to={56} suffix="%" />, label: t('stats.4.label'),
      source: 'Sanghvi et al., Glob Health Sci Pract, 2019', href: 'https://doi.org/10.9745/GHSP-D-19-00195' },
  ];
  return (
    <section id="problem" aria-label={t('stats.aria')} className="border-b border-plum-900/10 bg-paper-50">
      <div className="mx-auto grid grid-cols-1 max-w-[1320px] gap-px overflow-hidden px-5 py-20 sm:grid-cols-2 sm:px-8 lg:grid-cols-4">
        {stats.map((s, i) => (
          <Reveal key={s.source} delay={i * 0.08} className="px-2 py-6 sm:px-6">
            <p className="text-[clamp(2.8rem,4.5vw,4rem)] font-semibold leading-none tracking-tight text-plum-900">{s.value}</p>
            <p className="mt-4 max-w-[16rem] text-ink-soft">{s.label}</p>
            <a href={s.href} target="_blank" rel="noreferrer" className="mt-3 inline-block font-mono text-[11px] uppercase tracking-widest text-plum-600 underline decoration-plum-300 underline-offset-4 hover:text-plum-900">{s.source}</a>
          </Reveal>
        ))}
      </div>
      <p className="mx-auto max-w-[1320px] px-5 pb-12 text-sm text-ink-soft sm:px-8">
        {t('stats.footnoteBefore')}
        <a className="underline underline-offset-4" href="https://www.healthdata.org/research-analysis/library/stillbirths-22-and-28-weeks-gestation-or-longer-states-india-findings" target="_blank" rel="noreferrer">IHME</a>
        {t('stats.footnoteAfter')}
      </p>
    </section>
  );
}

function Problem() {
  const { t } = useI18n();
  return (
    <section className="bg-paper-50 py-28 sm:py-36">
      <div className="mx-auto max-w-[1320px] px-5 sm:px-8">
        <Reveal>
          <p className="max-w-5xl font-display text-[clamp(2.2rem,4.6vw,4.2rem)] leading-[1.05] text-plum-900">
            {t('problem.quoteBefore')}{' '}
            <em className="text-marigold-700">{t('problem.quoteAccent')}</em>
          </p>
        </Reveal>
        <div className="mt-16 grid grid-cols-1 gap-10 md:grid-cols-3">
          {[
            [t('problem.1.title'), t('problem.1.body')],
            [t('problem.2.title'), t('problem.2.body')],
            [t('problem.3.title'), t('problem.3.body')],
          ].map(([title, body], i) => (
            <Reveal key={i} delay={i * 0.1}>
              <div className="h-px w-full bg-plum-900/15" />
              <p className="mt-6 font-mono text-sm text-marigold-700">0{i + 1}</p>
              <h3 className="mt-2 font-display text-3xl text-plum-900">{title}</h3>
              <p className="mt-3 leading-relaxed text-ink-soft">{body}</p>
            </Reveal>
          ))}
        </div>
      </div>
    </section>
  );
}

function Languages() {
  const { t } = useI18n();
  const row = [...LOCALES, ...LOCALES];
  return (
    <section aria-label={t('languages.aria')} className="overflow-hidden bg-plum-950 py-20 text-paper-50">
      <p className="eyebrow mb-3 text-center text-marigold-300">{t('languages.eyebrow')}</p>
      <p className="mb-10 px-5 text-center text-paper-300">
        {t('languages.subtitle')}
      </p>
      <div className="flex w-max animate-marquee gap-14 pr-14 motion-reduce:animate-none" dir="ltr" aria-hidden="true">
        {row.map((l, i) => (
          <span key={i} lang={l.locale} className="whitespace-nowrap font-display text-[clamp(2.8rem,6vw,5.5rem)] leading-none text-paper-100/90">
            {l.native}<span className="ml-14 text-marigold-500">·</span>
          </span>
        ))}
      </div>
      <p className="sr-only">{LOCALES.map((l) => l.name).join(', ')}</p>
    </section>
  );
}

function Safety() {
  const { t } = useI18n();
  const principles = [
    { icon: <Shield />, title: t('safety.1.title'), body: t('safety.1.body') },
    { icon: <Speaker />, title: t('safety.2.title'), body: t('safety.2.body') },
    { icon: <Check />, title: t('safety.3.title'), body: t('safety.3.body') },
    { icon: <Heart />, title: t('safety.4.title'), body: t('safety.4.body') },
    { icon: <Globe />, title: t('safety.5.title'), body: t('safety.5.body') },
    { icon: <Users />, title: t('safety.6.title'), body: t('safety.6.body') },
  ];
  return (
    <section id="safety" className="bg-paper-50 py-28 sm:py-36">
      <div className="mx-auto max-w-[1320px] px-5 sm:px-8">
        <Reveal>
          <p className="eyebrow text-plum-500">{t('safety.eyebrow')}</p>
          <h2 className="mt-4 max-w-4xl font-display text-[clamp(2.6rem,5vw,4.4rem)] leading-[0.95] text-plum-900">
            {t('safety.title')}
          </h2>
        </Reveal>
        <div className="mt-14 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {principles.map((p, i) => (
            <Reveal key={i} delay={(i % 3) * 0.08} className="rounded-[26px] border border-plum-900/10 bg-white p-7">
              <span className="grid size-11 place-items-center rounded-2xl bg-plum-900/5 text-plum-700">{p.icon}</span>
              <h3 className="mt-5 text-xl font-semibold text-plum-900">{p.title}</h3>
              <p className="mt-2 leading-relaxed text-ink-soft">{p.body}</p>
            </Reveal>
          ))}
        </div>
      </div>
    </section>
  );
}

function Architecture() {
  const { t } = useI18n();
  const cols: { title: string; icon: ReactNode; items: string[] }[] = [
    { title: t('arch.1.title'), icon: <Phone />, items: [t('arch.1.i1'), t('arch.1.i2'), t('arch.1.i3'), t('arch.1.i4')] },
    { title: t('arch.2.title'), icon: <Shield />, items: [t('arch.2.i1'), t('arch.2.i2'), t('arch.2.i3'), t('arch.2.i4')] },
    { title: t('arch.3.title'), icon: <Globe />, items: [t('arch.3.i1'), t('arch.3.i2'), t('arch.3.i3'), t('arch.3.i4')] },
  ];
  return (
    <section id="architecture" className="bg-paper-100 py-28 sm:py-36">
      <div className="mx-auto max-w-[1320px] px-5 sm:px-8">
        <Reveal>
          <p className="eyebrow text-plum-500">{t('arch.eyebrow')}</p>
          <h2 className="mt-4 max-w-4xl font-display text-[clamp(2.6rem,5vw,4.4rem)] leading-[0.95] text-plum-900">{t('arch.title')}</h2>
        </Reveal>
        <div className="relative mt-14 grid grid-cols-1 gap-4 lg:grid-cols-3">
          <div aria-hidden="true" className="absolute left-[16%] right-[16%] top-[3.25rem] hidden h-px bg-gradient-to-r from-plum-300 via-marigold-400 to-plum-300 lg:block" />
          {cols.map((c, i) => (
            <Reveal key={i} delay={i * 0.1} className="relative rounded-[28px] bg-white p-7 shadow-[0_30px_70px_-50px_rgb(38_13_31/0.5)]">
              <span className="relative z-10 grid size-12 place-items-center rounded-2xl bg-plum-800 text-paper-50">{c.icon}</span>
              <h3 className="mt-5 font-display text-3xl text-plum-900">{c.title}</h3>
              <ul className="mt-4 space-y-2.5">
                {c.items.map((it, j) => (
                  <li key={j} className="flex gap-2.5 text-ink-soft"><span className="mt-2 size-1.5 shrink-0 rounded-full bg-marigold-500" />{it}</li>
                ))}
              </ul>
            </Reveal>
          ))}
        </div>
      </div>
    </section>
  );
}

function Pilot() {
  const { t } = useI18n();
  const goals = [
    ['90%', t('pilot.1')],
    ['90%', t('pilot.2')],
    ['98%', t('pilot.3')],
    ['80%', t('pilot.4')],
    ['80%', t('pilot.5')],
  ];
  return (
    <section id="pilot" className="bg-plum-950 py-28 text-paper-50 sm:py-36">
      <div className="mx-auto grid grid-cols-1 max-w-[1320px] gap-14 px-5 sm:px-8 lg:grid-cols-[0.9fr_1.1fr]">
        <Reveal>
          <p className="eyebrow text-marigold-300">{t('pilot.eyebrow')}</p>
          <h2 className="mt-4 font-display text-[clamp(2.6rem,5vw,4.2rem)] leading-[0.95]">{t('pilot.title')}</h2>
          <p className="mt-6 max-w-lg text-lg leading-relaxed text-paper-300">
            {t('pilot.body')}
          </p>
        </Reveal>
        <ul className="divide-y divide-white/10">
          {goals.map(([v, label], i) => (
            <li key={i}>
              <Reveal delay={i * 0.06} className="flex items-baseline gap-6 py-5">
                <span className="w-24 shrink-0 text-4xl font-semibold text-marigold-400">≥{v}</span>
                <span className="text-paper-200">{label}</span>
              </Reveal>
            </li>
          ))}
        </ul>
      </div>
    </section>
  );
}

function FAQ() {
  const { t } = useI18n();
  const faqs = [
    [t('faq.1.q'), t('faq.1.a')],
    [t('faq.2.q'), t('faq.2.a')],
    [t('faq.3.q'), t('faq.3.a')],
    [t('faq.4.q'), t('faq.4.a')],
    [t('faq.5.q'), t('faq.5.a')],
    [t('faq.6.q'), t('faq.6.a')],
    [t('faq.7.q'), t('faq.7.a')],
    [t('faq.8.q'), t('faq.8.a')],
    [t('faq.9.q'), t('faq.9.a')],
  ];
  return (
    <section id="faq" className="bg-paper-50 py-28 sm:py-36">
      <div className="mx-auto grid grid-cols-1 max-w-[1320px] gap-12 px-5 sm:px-8 lg:grid-cols-[0.7fr_1.3fr]">
        <Reveal>
          <p className="eyebrow text-plum-500">{t('faq.eyebrow')}</p>
          <h2 className="mt-4 font-display text-[clamp(2.6rem,5vw,4.2rem)] leading-[0.95] text-plum-900">{t('faq.title')}</h2>
        </Reveal>
        <div className="divide-y divide-plum-900/10 border-y border-plum-900/10">
          {faqs.map(([q, a], i) => (
            <details key={i} className="group py-2">
              <summary className="flex min-h-14 cursor-pointer list-none items-center justify-between gap-6 py-3 text-lg font-medium text-plum-900 marker:hidden">
                {q}
                <span className="grid size-8 shrink-0 place-items-center rounded-full border border-plum-900/15 text-plum-700 transition group-open:rotate-45">+</span>
              </summary>
              <p className="max-w-3xl pb-5 leading-relaxed text-ink-soft">{a}</p>
            </details>
          ))}
        </div>
      </div>
    </section>
  );
}

function FinalCTA() {
  const { t } = useI18n();
  return (
    <section className="relative overflow-hidden bg-marigold-400 py-28 text-plum-950 sm:py-36">
      <div aria-hidden="true" data-text="पहली साँस" className="watermark pointer-events-none absolute -bottom-[0.25em] left-1/2 -translate-x-1/2 select-none whitespace-nowrap font-deva text-[18vw] leading-none text-plum-950/[0.07]" />
      <div className="relative mx-auto max-w-[1320px] px-5 text-center sm:px-8">
        <Reveal>
          <h2 className="mx-auto max-w-4xl font-display text-[clamp(3rem,7vw,6.5rem)] leading-[0.9]">{t('cta.title')}</h2>
          <p className="mx-auto mt-6 max-w-xl text-lg text-plum-900/80">
            {t('cta.body')}
          </p>
          <Link to="/app" className="mt-10 inline-flex h-16 items-center gap-3 rounded-full bg-plum-950 px-9 text-lg font-semibold text-paper-50 transition hover:bg-plum-800">
            {t('site.openWard')} <ArrowRight />
          </Link>
          <p className="mt-6 text-sm text-plum-900/70">{t('cta.note')}</p>
        </Reveal>
      </div>
    </section>
  );
}
