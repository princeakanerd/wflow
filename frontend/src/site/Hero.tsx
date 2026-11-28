import clsx from 'clsx';
import { AnimatePresence, motion, useReducedMotion } from 'motion/react';
import { useEffect, useState } from 'react';
import { Link } from 'react-router';
import { AlertTriangle, ArrowRight, Check, Clock, Mic } from '../components/icons';

// The demo cycles through a real exchange. Commands are Hindi and Hinglish,
// the two languages the grammar interprets today.
const SCRIPT = [
  { say: 'Bed teen, dhadkan ek sau chalis', reply: 'Bed 3 · FHR 140 · saved', tone: 'ok', point: 140 },
  { say: 'बेड तीन, धड़कन एक सौ चार', reply: 'Bed 3: 104? Sahi?', tone: 'pending', point: null },
  { say: 'Haan', reply: 'Bed 3, dhadkan 104. Doctor ko abhi bulaiye.', tone: 'alert', point: 104 },
  { say: 'Doctor ko bata diya', reply: 'Action logged · 10:48 · repeat stopped', tone: 'ok', point: null },
] as const;

const BASE = [138, 142, 136, 144, 141, 139, 146, 143];

export function Hero() {
  const reduce = useReducedMotion();
  return (
    <section className="relative isolate overflow-hidden bg-plum-950 text-paper-50">
      <div className="grid-paper-dark absolute inset-0 -z-10 opacity-60" />
      <div className="absolute inset-0 -z-10 bg-[radial-gradient(ellipse_at_70%_35%,rgb(229_154_38/0.16),transparent_55%),radial-gradient(ellipse_at_10%_90%,rgb(127_61_102/0.45),transparent_60%)]" />
      <div aria-hidden="true" data-text="साँस" className="watermark pointer-events-none absolute -right-[4vw] top-[16%] -z-10 select-none font-deva text-[24vw] leading-none text-white/[0.04]" />
      {/* A thin chamfered frame, inset from the edges. */}
      <div aria-hidden="true" className="frame pointer-events-none absolute inset-3 -z-10 border border-white/10 sm:inset-5" />

      <div className="mx-auto grid grid-cols-1 min-h-[100svh] max-w-[1320px] items-center gap-14 px-5 pb-24 pt-32 sm:px-8 lg:grid-cols-[1.08fr_1fr] lg:pt-28">
        <div>
          <motion.p className="eyebrow text-marigold-300" initial={reduce ? false : { opacity: 0 }} animate={{ opacity: 1 }} transition={{ delay: 0.2 }}>
            Voice-first · WHO Labour Care Guide · 15 languages
          </motion.p>
          <motion.h1
            className="mt-6 font-display text-[clamp(3.4rem,8.4vw,7.4rem)] leading-[0.88] tracking-[-0.02em]"
            initial={reduce ? false : { opacity: 0, y: 30 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 1, ease: [0.22, 1, 0.36, 1] }}
          >
            The labour chart
            <br />
            that <em className="text-marigold-400">listens.</em>
          </motion.h1>
          <motion.p className="mt-8 max-w-[34rem] text-lg leading-relaxed text-paper-200" initial={reduce ? false : { opacity: 0, y: 20 }} animate={{ opacity: 1, y: 0 }} transition={{ delay: 0.25, duration: 0.9 }}>
            A nurse's hands are gloved and on the mother. Pehli Saans turns the readings she already calls out, in her own
            language, into a complete partograph, reads every value back, and speaks up the moment a WHO limit is crossed.
          </motion.p>
          <motion.div className="mt-10 flex flex-wrap items-center gap-3" initial={reduce ? false : { opacity: 0, y: 20 }} animate={{ opacity: 1, y: 0 }} transition={{ delay: 0.4, duration: 0.9 }}>
            <Link to="/app" className="inline-flex h-14 items-center gap-2.5 rounded-full bg-marigold-500 px-7 font-semibold text-plum-950 transition hover:bg-marigold-400">
              Step into the ward <ArrowRight size={18} />
            </Link>
            <a href="#how" className="inline-flex h-14 items-center gap-2 rounded-full border border-white/20 px-7 text-paper-100 transition hover:bg-white/5">
              See how it works
            </a>
          </motion.div>
          <motion.ul className="mt-12 flex flex-wrap gap-x-8 gap-y-3 text-sm text-paper-300" initial={reduce ? false : { opacity: 0 }} animate={{ opacity: 1 }} transition={{ delay: 0.7 }}>
            {['Gloves on', 'Eyes on the mother', 'Every value read back', 'Works offline'].map((t) => (
              <li key={t} className="flex items-center gap-2"><span className="size-1.5 rounded-full bg-marigold-400" />{t}</li>
            ))}
          </motion.ul>
        </div>

        <HeroDemo />
      </div>

      <a href="#problem" className="absolute bottom-8 right-10 hidden flex-col items-center gap-3 text-paper-300 lg:flex">
        <span className="eyebrow">Scroll to continue</span>
        <span className="relative h-14 w-px overflow-hidden bg-white/15">
          <span className="absolute inset-x-0 top-0 h-1/2 bg-marigold-400" style={{ animation: 'scrollcue 2.2s linear infinite' }} />
        </span>
      </a>
    </section>
  );
}

function HeroDemo() {
  const reduce = useReducedMotion();
  const [step, setStep] = useState(0);
  useEffect(() => {
    if (reduce) return;
    const t = setInterval(() => setStep((s) => (s + 1) % SCRIPT.length), 3400);
    return () => clearInterval(t);
  }, [reduce]);
  const line = SCRIPT[step]!;
  const added = SCRIPT.slice(0, step + 1).flatMap((s) => (s.point ? [s.point] : []));
  const points = [...BASE, ...added];

  // Plot geometry: FHR 80–200 bpm over a 10-slot window.
  const W = 520, H = 250, left = 44, top = 18, bottom = 30;
  const x = (i: number) => left + (i * (W - left - 16)) / 11;
  const y = (v: number) => top + ((200 - v) * (H - top - bottom)) / 120;
  const path = points.map((v, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)} ${y(v).toFixed(1)}`).join(' ');
  const last = points.length - 1;
  const lastValue = points[last]!;
  const abnormal = lastValue < 110 || lastValue >= 160;

  return (
    <motion.div className="relative mx-auto w-full max-w-[600px]" initial={reduce ? false : { opacity: 0, y: 40, rotate: 1.5 }} animate={{ opacity: 1, y: 0, rotate: -1.2 }} transition={{ delay: 0.3, duration: 1.2, ease: [0.22, 1, 0.36, 1] }}>
      <div className="relative rounded-[28px] bg-paper-100 p-5 text-ink shadow-[0_50px_120px_-40px_rgb(0_0_0/0.8)] ring-1 ring-black/5 sm:p-6">
        <div className="mb-3 flex items-center justify-between">
          <div>
            <p className="eyebrow text-plum-500">Bed 3 · Meena · 7 cm</p>
            <p className="font-display text-2xl text-plum-900">Fetal heart rate</p>
          </div>
          <span className="flex items-center gap-1.5 rounded-full bg-plum-900/5 px-3 py-1.5 font-mono text-xs text-plum-700">
            <Clock size={14} /> 10:48 IST
          </span>
        </div>
        <svg viewBox={`0 0 ${W} ${H}`} className="grid-paper w-full rounded-xl bg-white" role="img"
          aria-label={`Fetal heart rate chart, latest ${lastValue} beats per minute${abnormal ? ', below the 110 limit' : ''}`}>
          <rect x={left} y={y(160)} width={W - left - 16} height={y(110) - y(160)} fill="#7d43a0" opacity="0.09" />
          {[110, 160].map((v) => (
            <g key={v}>
              <line x1={left} x2={W - 16} y1={y(v)} y2={y(v)} stroke="#7d43a0" strokeOpacity="0.35" strokeWidth="1" />
              <text x={W - 18} y={y(v) - 5} textAnchor="end" className="fill-ink-soft font-mono text-[10px]">{v}</text>
            </g>
          ))}
          {[80, 120, 160, 200].map((v) => (
            <text key={v} x={left - 8} y={y(v) + 3} textAnchor="end" className="fill-ink-soft font-mono text-[10px]">{v}</text>
          ))}
          {Array.from({ length: 12 }, (_, i) => (
            <line key={i} x1={x(i)} x2={x(i)} y1={H - bottom} y2={H - bottom + (i % 2 ? 4 : 8)} stroke="#21171c" strokeOpacity="0.4" />
          ))}
          {['08:00', '09:00', '10:00', '11:00'].map((t, i) => (
            <text key={t} x={x(i * 3 + 1)} y={H - 6} textAnchor="middle" className="fill-ink-soft font-mono text-[10px]">{t}</text>
          ))}
          <motion.path d={path} fill="none" stroke="#7d43a0" strokeWidth="2" strokeLinejoin="round" strokeLinecap="round"
            initial={reduce ? false : { pathLength: 0 }} animate={{ pathLength: 1 }} transition={{ duration: 1.4, delay: 0.6 }} />
          {points.map((v, i) => {
            const bad = v < 110 || v >= 160;
            return bad ? (
              <rect key={i} x={x(i) - 6} y={y(v) - 6} width="12" height="12" transform={`rotate(45 ${x(i)} ${y(v)})`} fill="#c0262d" stroke="#fff" strokeWidth="2" />
            ) : (
              <circle key={i} cx={x(i)} cy={y(v)} r={i === last ? 5.5 : 4} fill="#7d43a0" stroke="#fff" strokeWidth="2" />
            );
          })}
        </svg>

        <div className="mt-4 grid grid-cols-3 gap-2 text-center text-xs">
          {[['Cervix', '7 cm'], ['Contractions', '3 / 10 min'], ['Liquor', 'Clear']].map(([k, v]) => (
            <div key={k} className="rounded-xl bg-white px-2 py-2.5">
              <p className="text-ink-soft">{k}</p>
              <p className="mt-0.5 font-semibold text-plum-900">{v}</p>
            </div>
          ))}
        </div>
      </div>

      {/* What the nurse said, and what the chart said back. */}
      <div className="absolute -left-4 -top-10 w-[78%] sm:-left-10" aria-live="polite">
        <AnimatePresence mode="wait">
          <motion.div key={step} initial={reduce ? false : { opacity: 0, y: 10, scale: 0.96 }} animate={{ opacity: 1, y: 0, scale: 1 }} exit={{ opacity: 0, y: -8 }}
            transition={{ duration: 0.45 }}
            className="flex items-center gap-3 rounded-2xl bg-plum-800/95 px-4 py-3 text-paper-50 shadow-2xl ring-1 ring-white/10 backdrop-blur">
            <span className="grid size-9 shrink-0 animate-pulse-ring place-items-center rounded-full bg-marigold-500 text-plum-950"><Mic size={18} /></span>
            <span className="text-[0.95rem] leading-snug"><span className="text-paper-300">Nurse: </span>“{line.say}”</span>
          </motion.div>
        </AnimatePresence>
      </div>
      <div className="absolute -bottom-7 right-2 sm:-right-6">
        <AnimatePresence mode="wait">
          <motion.div key={step} initial={reduce ? false : { opacity: 0, y: 10 }} animate={{ opacity: 1, y: 0 }} exit={{ opacity: 0 }} transition={{ duration: 0.45, delay: 0.5 }}
            className={clsx('flex max-w-[22rem] items-center gap-2.5 rounded-2xl px-4 py-3 text-sm font-medium shadow-2xl',
              line.tone === 'ok' && 'bg-ok text-white', line.tone === 'pending' && 'bg-marigold-400 text-plum-950', line.tone === 'alert' && 'bg-alert text-white')}>
            {line.tone === 'alert' ? <AlertTriangle size={18} /> : line.tone === 'pending' ? <Clock size={18} /> : <Check size={18} />}
            {line.reply}
          </motion.div>
        </AnimatePresence>
      </div>
    </motion.div>
  );
}
