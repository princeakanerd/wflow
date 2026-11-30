import { AnimatePresence, motion, useMotionValue, useReducedMotion, useSpring, useTransform } from 'motion/react';
import { useEffect, useState, type MouseEvent } from 'react';
import { Check, Mic } from '../components/icons';
import { useI18n } from '../i18n';

const EASE = [0.22, 1, 0.36, 1] as const;

// What a nurse says, and what the ward reads back, in four of its languages.
const SPOKEN = [
  { lang: 'hi', said: 'बेड तीन, धड़कन एक सौ चालीस', back: 'बेड 3, मीना · धड़कन 140 · पुष्टि करें?', yes: 'हाँ' },
  { lang: 'en', said: 'Bed 2, BP 120 by 80', back: 'Bed 2, Rukhsana · BP 120/80 · Confirm?', yes: 'Haan' },
  { lang: 'ta', said: 'படுக்கை நான்கு, துடிப்பு 138', back: 'படுக்கை 4, பூஜா · 138 · உறுதியா?', yes: 'ஆம்' },
  { lang: 'bn', said: 'বেড এক, নাড়ি আটাশি', back: 'বেড 1, সুনিতা · নাড়ি 88 · নিশ্চিত?', yes: 'হ্যাঁ' },
];

/** A fetal heart-rate trace across the partograph's normal band. */
function trace(width: number): string {
  let d = 'M0 50';
  for (let x = 0; x <= width; x += 6) {
    const y = 50 + Math.sin(x / 23) * 7 + Math.sin(x / 7.3) * 3 + (x % 96 === 0 ? -14 : 0);
    d += ` L${x} ${y.toFixed(1)}`;
  }
  return d;
}

/** The voice card: a command spoken, read back, confirmed and saved, in turn. */
function VoiceLoop({ saved }: { saved: string }) {
  const reduce = useReducedMotion();
  const [i, setI] = useState(0);
  const [step, setStep] = useState(0); // 0 hearing, 1 read back, 2 saved
  useEffect(() => {
    if (reduce) return;
    const id = window.setInterval(() => {
      setStep((s) => {
        if (s < 2) return s + 1;
        setI((n) => (n + 1) % SPOKEN.length);
        return 0;
      });
    }, 1700);
    return () => window.clearInterval(id);
  }, [reduce]);
  const line = SPOKEN[i]!;
  return (
    <div className="w-[19rem] rounded-[22px] border border-white/10 bg-white/[0.06] p-4 backdrop-blur-md">
      <div className="flex items-center gap-3">
        <span className="relative grid size-11 shrink-0 place-items-center rounded-full bg-marigold-400 text-plum-950">
          {step === 0 && !reduce && <span className="absolute inset-0 animate-ping rounded-full bg-marigold-400/50" />}
          <Mic size={20} />
        </span>
        <span className="flex h-8 flex-1 items-center gap-[3px]" aria-hidden="true">
          {Array.from({ length: 22 }, (_, k) => (
            <motion.span key={k} className="w-[3px] rounded-full bg-marigold-300/80"
              animate={reduce || step !== 0 ? { height: 4 } : { height: [4, 6 + ((k * 7) % 22), 4] }}
              transition={{ duration: 0.6 + (k % 5) * 0.08, repeat: Infinity, ease: 'easeInOut' }} />
          ))}
        </span>
      </div>
      <AnimatePresence mode="wait">
        <motion.div key={i} initial={{ opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }} exit={{ opacity: 0, y: -8 }} transition={{ duration: 0.4 }}
          className="mt-3 space-y-2 text-sm" lang={line.lang}>
          <p className="rounded-2xl rounded-tl-sm bg-white/10 px-3 py-2 text-paper-50">“{line.said}”</p>
          <motion.p animate={{ opacity: step >= 1 ? 1 : 0.15 }} className="rounded-2xl rounded-tr-sm bg-paper-50 px-3 py-2 text-plum-950">
            {line.back}
          </motion.p>
          <motion.p animate={{ opacity: step >= 2 ? 1 : 0 }} className="flex items-center justify-between text-xs">
            <span className="rounded-full bg-white/10 px-2.5 py-1 text-paper-100">“{line.yes}”</span>
            <span className="flex items-center gap-1 rounded-full bg-ok px-2.5 py-1 font-semibold text-white"><Check size={12} /> {saved}</span>
          </motion.p>
        </motion.div>
      </AnimatePresence>
    </div>
  );
}

/**
 * The opening: a labour ward at the moment of the first breath. The birth,
 * framed in an arch; the partograph's grid with a fetal heart trace sweeping
 * across it; and a nurse's words charted by voice, in turn, in four
 * languages. Era-residence's quiet frame and type; the content is ours.
 */
export function Opening() {
  const { t } = useI18n();
  const reduce = useReducedMotion();
  const mx = useMotionValue(0);
  const my = useMotionValue(0);
  const sx = useSpring(mx, { stiffness: 60, damping: 18 });
  const sy = useSpring(my, { stiffness: 60, damping: 18 });
  const archX = useTransform(sx, (v) => v * -14);
  const archY = useTransform(sy, (v) => v * -10);
  const photoX = useTransform(sx, (v) => v * 18);
  const photoY = useTransform(sy, (v) => v * 14);
  const move = (e: MouseEvent<HTMLElement>) => {
    if (reduce) return;
    const r = e.currentTarget.getBoundingClientRect();
    mx.set((e.clientX - r.left) / r.width - 0.5);
    my.set((e.clientY - r.top) / r.height - 0.5);
  };
  const facts = [t('opening.fact1'), t('opening.fact2'), t('opening.fact3')];

  return (
    <section onMouseMove={move} aria-label={t('brand.name')}
      className="relative isolate flex h-[100svh] min-h-[620px] items-center justify-center overflow-hidden bg-[#2a0a1d] text-paper-50">
      {/* The partograph: its grid, the normal band, and a heart trace sweeping across. */}
      <div aria-hidden="true" className="grid-paper-dark absolute inset-0 -z-20 opacity-50" />
      <svg aria-hidden="true" viewBox="0 0 1440 100" preserveAspectRatio="none" className="absolute inset-x-0 top-[58%] -z-10 h-40 w-full">
        <rect x="0" y="36" width="1440" height="28" fill="rgb(201 167 232 / 0.06)" />
        <motion.path d={trace(1440)} fill="none" stroke="rgb(242 184 79 / 0.55)" strokeWidth="1.6" vectorEffect="non-scaling-stroke"
          initial={{ pathLength: reduce ? 1 : 0 }} animate={{ pathLength: 1 }}
          transition={{ duration: 3.2, ease: 'easeInOut', repeat: reduce ? 0 : Infinity, repeatDelay: 1.2 }} />
      </svg>
      <div aria-hidden="true" className="absolute inset-0 -z-10 bg-[radial-gradient(ellipse_at_50%_45%,transparent_30%,#2a0a1d_80%)]" />
      <motion.div aria-hidden="true" className="frame pointer-events-none absolute inset-3 -z-10 border border-white/10 sm:inset-5"
        initial={reduce ? false : { opacity: 0, scale: 1.03 }} animate={{ opacity: 1, scale: 1 }} transition={{ duration: 1.6, ease: EASE }} />

      {/* The birth, framed in an arch. */}
      <motion.div style={{ x: archX, y: archY }}
        className="absolute top-1/2 h-[min(64vh,560px)] w-[min(62vw,400px)] -translate-y-[52%] overflow-hidden rounded-t-full border border-white/15 shadow-[0_40px_120px_-40px_rgb(0_0_0/0.9)]"
        initial={reduce ? false : { opacity: 0, clipPath: 'inset(100% 0 0 0)' }}
        animate={{ opacity: 1, clipPath: 'inset(0% 0 0 0)' }} transition={{ delay: 0.2, duration: 1.6, ease: EASE }}>
        <motion.img src="/photos/labour-ward.jpg" alt="" style={{ x: photoX, y: photoY, scale: 1.15 }}
          className="size-full object-cover object-[40%_center] brightness-[0.62] saturate-[0.85]" />
        <div className="absolute inset-0 bg-gradient-to-t from-[#2a0a1d] via-[#2a0a1d]/10 to-transparent" />
      </motion.div>

      {/* The name, over the arch. */}
      <div className="relative mt-[22vh] text-center sm:mt-[26vh]">
        <motion.p className="font-display text-[clamp(3.6rem,9vw,8.5rem)] leading-[0.85] tracking-[-0.02em] [text-shadow:0_8px_40px_rgb(0_0_0/0.55)]"
          initial={reduce ? false : { opacity: 0, y: 40 }} animate={{ opacity: 1, y: 0 }} transition={{ delay: 0.6, duration: 1.3, ease: EASE }}>
          Pehli Saans
        </motion.p>
        <motion.p lang="hi" className="mt-1 font-deva text-[clamp(1.4rem,3vw,2.4rem)] italic text-marigold-300"
          initial={reduce ? false : { opacity: 0, filter: 'blur(6px)' }} animate={{ opacity: 1, filter: 'blur(0px)' }} transition={{ delay: 1.2, duration: 1.2 }}>
          पहली साँस
        </motion.p>
        <motion.p className="mt-3 text-sm uppercase tracking-[0.32em] text-paper-200"
          initial={reduce ? false : { opacity: 0 }} animate={{ opacity: 1 }} transition={{ delay: 1.5, duration: 1 }}>
          {t('opening.tagline')}
        </motion.p>
      </div>

      {/* Left: a nurse's words, charted by voice. */}
      <motion.div className="absolute left-10 top-1/2 hidden -translate-y-1/2 xl:block"
        initial={reduce ? false : { opacity: 0, x: -24 }} animate={{ opacity: 1, x: 0 }} transition={{ delay: 1.6, duration: 1, ease: EASE }}>
        <p className="mb-3 text-[11px] font-semibold uppercase tracking-[0.24em] text-marigold-300">{t('opening.voiceLabel')}</p>
        <VoiceLoop saved={t('opening.saved')} />
      </motion.div>

      {/* Right: what it promises. */}
      <motion.ul className="absolute right-12 top-1/2 hidden -translate-y-1/2 space-y-5 text-end xl:block"
        initial={reduce ? false : { opacity: 0, x: 24 }} animate={{ opacity: 1, x: 0 }} transition={{ delay: 1.75, duration: 1, ease: EASE }}>
        {facts.map((f, k) => (
          <li key={f} className="max-w-[15rem]">
            <span className="block font-display text-4xl leading-none text-paper-50">{['15', '1', '0'][k]}</span>
            <span className="mt-1 block text-sm text-paper-300">{f}</span>
          </li>
        ))}
      </motion.ul>

      {/* Scroll cue: a line that breathes. */}
      <div className="absolute bottom-7 flex flex-col items-center gap-3">
        <span className="relative h-12 w-px overflow-hidden bg-white/15" aria-hidden="true">
          <motion.span className="absolute inset-x-0 top-0 h-1/2 bg-paper-50"
            animate={reduce ? undefined : { y: ['-100%', '200%'] }} transition={{ duration: 2.2, repeat: Infinity, ease: 'easeInOut' }} />
        </span>
        <p className="text-[11px] font-semibold uppercase tracking-[0.18em] text-paper-300">{t('opening.scroll')}</p>
      </div>
    </section>
  );
}
