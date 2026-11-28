import { animate, useInView, useReducedMotion } from 'motion/react';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { Link } from 'react-router';
import { ArrowRight, Check, Globe, Heart, Phone, Shield, Speaker, Users } from '../components/icons';
import { LOCALES } from '../lib/format';
import { Features } from './Features';
import { Hero } from './Hero';
import { HowItWorks } from './HowItWorks';
import { Reveal } from './Reveal';
import { FollowUpSpotlight, InteropSpotlight, SentinelSpotlight } from './Spotlights';

export function Home() {
  return (
    <>
      <Hero />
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

// Every figure is quoted from, and links to, its primary source.
const STATS: { value: ReactNode; label: string; source: string; href: string }[] = [
  { value: <CountUp to={6} suffix="%" />, label: 'of 1,466 facility-birth records in Madhya Pradesh used the partograph',
    source: 'Chaturvedi et al., BMJ Open, 2015', href: 'https://doi.org/10.1136/bmjopen-2014-006211' },
  { value: <CountUp to={90.6} decimals={1} suffix="%" />, label: 'of births in India now happen in a health facility, where a chart should exist',
    source: 'NFHS-6 (2023-24), MoHFW, 2026', href: 'https://www.pib.gov.in/PressReleasePage.aspx?PRID=2266600' },
  { value: <CountUp to={46} suffix="%" />, label: 'of stillbirths worldwide happen during labour, when many can be prevented',
    source: 'UN IGME, Standing Up for Stillbirth, 2024', href: 'https://data.unicef.org/resources/standing-up-for-stillbirth-report/' },
  { value: <CountUp to={56} suffix="%" />, label: 'lower likelihood of poor newborn outcomes with an electronic partogram in Kenya',
    source: 'Sanghvi et al., Glob Health Sci Pract, 2019', href: 'https://doi.org/10.9745/GHSP-D-19-00195' },
];

function Stats() {
  return (
    <section id="problem" aria-label="Why it matters" className="border-b border-plum-900/10 bg-paper-50">
      <div className="mx-auto grid grid-cols-1 max-w-[1320px] gap-px overflow-hidden px-5 py-20 sm:grid-cols-2 sm:px-8 lg:grid-cols-4">
        {STATS.map((s, i) => (
          <Reveal key={s.source} delay={i * 0.08} className="px-2 py-6 sm:px-6">
            <p className="text-[clamp(2.8rem,4.5vw,4rem)] font-semibold leading-none tracking-tight text-plum-900">{s.value}</p>
            <p className="mt-4 max-w-[16rem] text-ink-soft">{s.label}</p>
            <a href={s.href} target="_blank" rel="noreferrer" className="mt-3 inline-block font-mono text-[11px] uppercase tracking-widest text-plum-600 underline decoration-plum-300 underline-offset-4 hover:text-plum-900">{s.source}</a>
          </Reveal>
        ))}
      </div>
      <p className="mx-auto max-w-[1320px] px-5 pb-12 text-sm text-ink-soft sm:px-8">
        India's health information system recorded 2.63 lakh stillbirths in 2019, an undercount: modelled estimates for 2023 are
        3.47 lakh at 28 weeks or more (<a className="underline underline-offset-4" href="https://www.healthdata.org/research-analysis/library/stillbirths-22-and-28-weeks-gestation-or-longer-states-india-findings" target="_blank" rel="noreferrer">IHME</a>).
        In Kenya, nurses using the electronic partogram acted on abnormal fetal readings 14.7% of the time, against 5.3% with paper.
      </p>
    </section>
  );
}

function Problem() {
  return (
    <section className="bg-paper-50 py-28 sm:py-36">
      <div className="mx-auto max-w-[1320px] px-5 sm:px-8">
        <Reveal>
          <p className="max-w-5xl font-display text-[clamp(2.2rem,4.6vw,4.2rem)] leading-[1.05] text-plum-900">
            Every half hour a nurse listens to a baby's heart. The number stays in her head, because her hands are gloved, sterile
            and <em className="text-marigold-700">on the mother.</em>
          </p>
        </Reveal>
        <div className="mt-16 grid grid-cols-1 gap-10 md:grid-cols-3">
          {[
            ['Gloved hands', "Touching a pen or a phone breaks sterility. So readings are remembered, written later, or lost, and the chart is empty exactly when it matters."],
            ['Six beds, one nurse', 'Each nurse watches three to six women at once. A heartbeat check falls due every thirty minutes, and every five once pushing starts.'],
            ['Tablets need hands too', 'Digital charts still mean tapping a screen; bedside monitors are bought per bed. Speaking is the one way to chart every reading with gloves on.'],
          ].map(([t, b], i) => (
            <Reveal key={t} delay={i * 0.1}>
              <div className="h-px w-full bg-plum-900/15" />
              <p className="mt-6 font-mono text-sm text-marigold-700">0{i + 1}</p>
              <h3 className="mt-2 font-display text-3xl text-plum-900">{t}</h3>
              <p className="mt-3 leading-relaxed text-ink-soft">{b}</p>
            </Reveal>
          ))}
        </div>
      </div>
    </section>
  );
}

function Languages() {
  const row = [...LOCALES, ...LOCALES];
  return (
    <section aria-label="Languages" className="overflow-hidden bg-plum-950 py-20 text-paper-50">
      <p className="eyebrow mb-3 text-center text-marigold-300">Spoken in the language of the room</p>
      <p className="mb-10 px-5 text-center text-paper-300">
        The twelve Indian languages are the mother tongue of 112.95 crore people, 93% of India (Census 2011).
      </p>
      <div className="flex w-max animate-marquee gap-14 pr-14 motion-reduce:animate-none" aria-hidden="true">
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

const PRINCIPLES = [
  { icon: <Shield />, title: 'Never diagnoses', body: 'It states what the WHO guide flags and asks for senior review. The doctor makes every clinical decision.' },
  { icon: <Speaker />, title: 'Every value read back', body: 'Nothing is saved until the nurse hears it and says “haan”. Near-limit and low-confidence values always need confirmation.' },
  { icon: <Check />, title: 'Rules, not guesses', body: 'Alerts follow deterministic, cited WHO thresholds with exact boundaries. No model decides what is abnormal.' },
  { icon: <Heart />, title: 'History is never rewritten', body: 'Corrections and voids keep the original, the reason and the author. Alerts from corrected data are invalidated, not hidden.' },
  { icon: <Globe />, title: 'Audio stays in the hospital', body: 'Speech engines run on the local network. Source audio is kept only on opt-in, and only for 24 hours, for audit.' },
  { icon: <Users />, title: 'Consent first, minimum data', body: 'Follow-up needs the mother’s recorded consent. Audit rows never hold phone numbers, reply text or full ABHA numbers.' },
];

function Safety() {
  return (
    <section id="safety" className="bg-paper-50 py-28 sm:py-36">
      <div className="mx-auto max-w-[1320px] px-5 sm:px-8">
        <Reveal>
          <p className="eyebrow text-plum-500">Safety by design</p>
          <h2 className="mt-4 max-w-4xl font-display text-[clamp(2.6rem,5vw,4.4rem)] leading-[0.95] text-plum-900">
            A misheard number must never hide danger.
          </h2>
        </Reveal>
        <div className="mt-14 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {PRINCIPLES.map((p, i) => (
            <Reveal key={p.title} delay={(i % 3) * 0.08} className="rounded-[26px] border border-plum-900/10 bg-white p-7">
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
  const cols: { title: string; icon: ReactNode; items: string[] }[] = [
    { title: 'At the bedside', icon: <Phone />, items: ['Installable web app (PWA) on any phone', 'On-device noise suppression and echo cancellation', 'Read-back, confirmation, big-number fallback', 'Offline outbox with idempotent sync'] },
    { title: 'In the hospital', icon: <Shield />, items: ['Go API with atomic, audited commits (SQLite)', 'WHO Labour Care Guide rules and the Labour Sentinel', 'Local speech: whisper.cpp, Piper, eSpeak NG, AI4Bharat', 'Background worker with a transactional outbox'] },
    { title: 'Beyond the hospital', icon: <Globe />, items: ['HL7 FHIR R4 export under the mother’s ABHA', 'ABDM exchange (designed; needs NHA registration)', 'WhatsApp check-ins in 15 languages', 'Urgent and routine tasks for the ASHA'] },
  ];
  return (
    <section id="architecture" className="bg-paper-100 py-28 sm:py-36">
      <div className="mx-auto max-w-[1320px] px-5 sm:px-8">
        <Reveal>
          <p className="eyebrow text-plum-500">Architecture</p>
          <h2 className="mt-4 max-w-4xl font-display text-[clamp(2.6rem,5vw,4.4rem)] leading-[0.95] text-plum-900">Built to run in a district hospital.</h2>
        </Reveal>
        <div className="relative mt-14 grid grid-cols-1 gap-4 lg:grid-cols-3">
          <div aria-hidden="true" className="absolute left-[16%] right-[16%] top-[3.25rem] hidden h-px bg-gradient-to-r from-plum-300 via-marigold-400 to-plum-300 lg:block" />
          {cols.map((c, i) => (
            <Reveal key={c.title} delay={i * 0.1} className="relative rounded-[28px] bg-white p-7 shadow-[0_30px_70px_-50px_rgb(38_13_31/0.5)]">
              <span className="relative z-10 grid size-12 place-items-center rounded-2xl bg-plum-800 text-paper-50">{c.icon}</span>
              <h3 className="mt-5 font-display text-3xl text-plum-900">{c.title}</h3>
              <ul className="mt-4 space-y-2.5">
                {c.items.map((it) => (
                  <li key={it} className="flex gap-2.5 text-ink-soft"><span className="mt-2 size-1.5 shrink-0 rounded-full bg-marigold-500" />{it}</li>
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
  const goals = [
    ['90%', 'of women in active labour with complete charts (heartbeat every 30 min)'],
    ['90%', 'of entries time-stamped within 5 minutes of the reading'],
    ['98%', 'of saved values matching the audio, on an audit of 500 entries'],
    ['80%', 'of alerts followed by a logged action within 15 minutes'],
    ['80%', 'of nurses still using it in month three'],
  ];
  return (
    <section id="pilot" className="bg-plum-950 py-28 text-paper-50 sm:py-36">
      <div className="mx-auto grid grid-cols-1 max-w-[1320px] gap-14 px-5 sm:px-8 lg:grid-cols-[0.9fr_1.1fr]">
        <Reveal>
          <p className="eyebrow text-marigold-300">How we would know it worked</p>
          <h2 className="mt-4 font-display text-[clamp(2.6rem,5vw,4.2rem)] leading-[0.95]">A three-month pilot, measured on actions, not charts.</h2>
          <p className="mt-6 max-w-lg text-lg leading-relaxed text-paper-300">
            Ten high-volume government labour rooms against ten similar ones. A chart alone has not been proven to save babies; acting on it
            does. So the pilot counts what happened after each alert.
          </p>
        </Reveal>
        <ul className="divide-y divide-white/10">
          {goals.map(([v, t], i) => (
            <li key={t}>
              <Reveal delay={i * 0.06} className="flex items-baseline gap-6 py-5">
                <span className="w-24 shrink-0 text-4xl font-semibold text-marigold-400">≥{v}</span>
                <span className="text-paper-200">{t}</span>
              </Reveal>
            </li>
          ))}
        </ul>
      </div>
    </section>
  );
}

const FAQS = [
  ['Does it diagnose, or tell the nurse what treatment to give?', 'No. It only states what the WHO Labour Care Guide flags, bed first, and asks for senior review. It never suggests a drug, a procedure or a delivery mode. The doctor decides.'],
  ['What if it mishears 104 as 140?', 'Every value is read back before it is saved, and confusable numbers are spelled out digit by digit ("one four zero, not one zero four"). Values near a limit, or heard with low confidence, always need an explicit “haan”. After two failures a large number pad appears.'],
  ['Does audio leave the hospital?', "Not with the local engines (whisper.cpp, Piper, eSpeak NG), which run on the hospital network. Source audio is kept only if the nurse opts in, for 24 hours. If a ward has no local recogniser, the app can use the browser's own speech recognition, and it says clearly that this may send audio to the browser vendor."],
  ['Which languages does it understand?', 'All fifteen, for typed, spoken and dictated commands, read-backs, alerts, handover and counselling. Every language’s grammar is exact on its tested commands, written as words or as digits. Hindi and English speech is also validated on recorded audio; in the other thirteen, a recogniser has not yet passed that gate, so every spoken value is read back digit by digit and must be confirmed.'],
  ['Does it work with Wispr Flow?', 'Yes. Turn on “Dictate with Wispr Flow” in the ward app, hold Ctrl + Win (Fn on a Mac) and speak: Flow types the command into the box and it is sent by itself. Flow’s digits, punctuation and Hinglish are read in every language, and Nepali and Sindhi were added because Flow lists them. Flow gives no confidence score, so every dictated value is read back as unverified, with the numbers it is easily confused with.'],
  ['What happens when the network drops?', 'Confirmed entries are kept on the phone and synced when the network returns, each with its own idempotency key, so nothing is saved twice. Queued, synced and conflicted entries are shown separately; a green tick only ever means the server has it.'],
  ['How does follow-up after discharge handle consent?', "The nurse records the mother's consent before enrolment. Messages go to the number she gives, in her language. Stopping follow-up cancels every unsent message, and audit logs never contain her number or her replies."],
  ['Does it connect to ABDM today?', 'It links the mother’s ABHA and exports her record as an HL7 FHIR document with the ABDM identifier. The live exchange through the ABDM gateway needs the facility to register with the National Health Authority; that step is designed and documented, not faked.'],
  ['Can it be used with real patients now?', 'Not yet. This is a prototype with synthetic data. Clinical use needs native-speaker review of every catalogue, clinical validation, and approval under the National Health Mission’s LaQshya programme.'],
];

function FAQ() {
  return (
    <section id="faq" className="bg-paper-50 py-28 sm:py-36">
      <div className="mx-auto grid grid-cols-1 max-w-[1320px] gap-12 px-5 sm:px-8 lg:grid-cols-[0.7fr_1.3fr]">
        <Reveal>
          <p className="eyebrow text-plum-500">Questions</p>
          <h2 className="mt-4 font-display text-[clamp(2.6rem,5vw,4.2rem)] leading-[0.95] text-plum-900">Asked by nurses, doctors and reviewers.</h2>
        </Reveal>
        <div className="divide-y divide-plum-900/10 border-y border-plum-900/10">
          {FAQS.map(([q, a]) => (
            <details key={q} className="group py-2">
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
  return (
    <section className="relative overflow-hidden bg-marigold-400 py-28 text-plum-950 sm:py-36">
      <div aria-hidden="true" data-text="पहली साँस" className="watermark pointer-events-none absolute -bottom-[0.25em] left-1/2 -translate-x-1/2 select-none whitespace-nowrap font-deva text-[18vw] leading-none text-plum-950/[0.07]" />
      <div className="relative mx-auto max-w-[1320px] px-5 text-center sm:px-8">
        <Reveal>
          <h2 className="mx-auto max-w-4xl font-display text-[clamp(3rem,7vw,6.5rem)] leading-[0.9]">Step into the labour room.</h2>
          <p className="mx-auto mt-6 max-w-xl text-lg text-plum-900/80">
            Four mothers, six beds, a simulated clock you can speed up. Chart by voice or by typing, watch the Sentinel count down,
            and follow a mother home.
          </p>
          <Link to="/app" className="mt-10 inline-flex h-16 items-center gap-3 rounded-full bg-plum-950 px-9 text-lg font-semibold text-paper-50 transition hover:bg-plum-800">
            Open the ward <ArrowRight />
          </Link>
          <p className="mt-6 text-sm text-plum-900/70">Synthetic data only. Not for clinical use.</p>
        </Reveal>
      </div>
    </section>
  );
}
