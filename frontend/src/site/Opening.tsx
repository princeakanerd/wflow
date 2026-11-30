import { motion, useMotionValue, useReducedMotion, useSpring, useTransform } from 'motion/react';
import type { MouseEvent } from 'react';
import { useI18n } from '../i18n';

const EASE = [0.22, 1, 0.36, 1] as const;

/** A letter-by-letter rise for the wordmark. */
function Rise({ text, delay }: { text: string; delay: number }) {
  const reduce = useReducedMotion();
  return (
    <span className="flex justify-center overflow-hidden" aria-hidden="true">
      {[...text].map((c, i) => (
        <motion.span key={i} className="inline-block"
          initial={reduce ? false : { y: '105%' }} animate={{ y: 0 }}
          transition={{ delay: delay + i * 0.06, duration: 1.1, ease: EASE }}>
          {c}
        </motion.span>
      ))}
    </span>
  );
}

/**
 * The opening: one quiet, full-screen title, as a residence brochure opens
 * (era-residence.com), before the product story. The name rises letter by
 * letter, "पहली साँस" is written beneath it, and the great faint साँस
 * behind drifts with the pointer.
 */
export function Opening() {
  const { t } = useI18n();
  const reduce = useReducedMotion();
  const mx = useMotionValue(0);
  const my = useMotionValue(0);
  const sx = useSpring(mx, { stiffness: 60, damping: 18 });
  const sy = useSpring(my, { stiffness: 60, damping: 18 });
  const bgX = useTransform(sx, (v) => v * -40);
  const bgY = useTransform(sy, (v) => v * -30);
  const fgX = useTransform(sx, (v) => v * 10);
  const fgY = useTransform(sy, (v) => v * 8);
  const move = (e: MouseEvent<HTMLElement>) => {
    if (reduce) return;
    const r = e.currentTarget.getBoundingClientRect();
    mx.set((e.clientX - r.left) / r.width - 0.5);
    my.set((e.clientY - r.top) / r.height - 0.5);
  };

  return (
    <section onMouseMove={move} aria-label={t('brand.name')}
      className="relative isolate flex h-[100svh] min-h-[560px] items-center justify-center overflow-hidden bg-[#2e0b20] text-paper-50">
      {/* The great faint word behind, drifting with the pointer. */}
      <motion.span aria-hidden="true" style={{ x: bgX, y: bgY }}
        className="pointer-events-none absolute -z-10 select-none font-deva text-[46vw] leading-none text-white/[0.035] [font-style:italic]">
        साँस
      </motion.span>
      <motion.div aria-hidden="true" className="frame pointer-events-none absolute inset-3 -z-10 border border-white/10 sm:inset-5"
        initial={reduce ? false : { opacity: 0, scale: 1.03 }} animate={{ opacity: 1, scale: 1 }} transition={{ duration: 1.6, ease: EASE }} />

      {/* Emblem: a breath, drawn as a heartbeat inside a petal. */}
      <motion.svg viewBox="0 0 48 48" className="absolute top-24 size-11 text-paper-50 sm:top-28" aria-hidden="true"
        initial={reduce ? false : { opacity: 0, rotate: -20 }} animate={{ opacity: 1, rotate: 0 }} transition={{ duration: 1.4, ease: EASE }}>
        <path d="M24 3c6 8 6 16 0 21-6-5-6-13 0-21zM24 45c-6-8-6-16 0-21 6 5 6 13 0 21zM3 24c8-6 16-6 21 0-5 6-13 6-21 0zM45 24c-8 6-16 6-21 0 5-6 13-6 21 0z"
          fill="none" stroke="currentColor" strokeWidth="1.4" />
        <circle cx="24" cy="24" r="2.2" className="fill-marigold-400" />
      </motion.svg>

      {/* Side words, letter-spaced like an inscription. */}
      <motion.p className="absolute left-[12%] top-1/2 hidden -translate-y-1/2 font-display text-2xl uppercase tracking-[0.6em] text-paper-200 lg:block"
        initial={reduce ? false : { opacity: 0, x: -20 }} animate={{ opacity: 1, x: 0 }} transition={{ delay: 1.1, duration: 1.2, ease: EASE }}>
        {t('opening.left')}
      </motion.p>
      <motion.p className="absolute right-[12%] top-1/2 hidden -translate-y-1/2 font-display text-2xl uppercase tracking-[0.6em] text-paper-200 lg:block"
        initial={reduce ? false : { opacity: 0, x: 20 }} animate={{ opacity: 1, x: 0 }} transition={{ delay: 1.1, duration: 1.2, ease: EASE }}>
        {t('opening.right')}
      </motion.p>

      {/* The name. */}
      <motion.div style={{ x: fgX, y: fgY }} className="relative text-center font-display uppercase leading-[0.82] tracking-[-0.01em]">
        <span className="sr-only">{t('brand.name')}</span>
        <span className="block origin-bottom scale-y-[1.25] text-[clamp(4.2rem,11vw,10rem)]"><Rise text="PEHLI" delay={0.3} /></span>
        <span className="mt-[0.18em] block origin-bottom scale-y-[1.25] text-[clamp(4.2rem,11vw,10rem)]"><Rise text="SAANS" delay={0.55} /></span>
        <motion.span aria-hidden="true" lang="hi"
          className="absolute -bottom-[0.6em] left-1/2 block -translate-x-1/2 -rotate-6 whitespace-nowrap font-deva text-[clamp(1.8rem,4vw,3.4rem)] normal-case italic text-marigold-300"
          initial={reduce ? false : { opacity: 0, y: 14, filter: 'blur(6px)' }} animate={{ opacity: 1, y: 0, filter: 'blur(0px)' }}
          transition={{ delay: 1.35, duration: 1.2, ease: EASE }}>
          पहली साँस
        </motion.span>
      </motion.div>

      {/* A frosted note, bottom left (oryzo.ai). */}
      <motion.div className="absolute bottom-10 left-10 hidden max-w-[17rem] rounded-2xl border border-white/10 bg-white/[0.06] p-5 backdrop-blur-md xl:block"
        initial={reduce ? false : { opacity: 0, y: 20 }} animate={{ opacity: 1, y: 0 }} transition={{ delay: 1.7, duration: 1, ease: EASE }}>
        <p className="text-sm font-semibold uppercase leading-snug tracking-wide">{t('opening.card')}</p>
        <p className="mt-6 border-t border-dashed border-white/25 pt-3 text-end text-sm text-paper-300">{t('opening.cardSub')}</p>
      </motion.div>

      {/* Scroll cue: a line that breathes, and the tagline. */}
      <div className="absolute bottom-8 flex flex-col items-center gap-5 sm:bottom-10">
        <span className="relative h-16 w-px overflow-hidden bg-white/15" aria-hidden="true">
          <motion.span className="absolute inset-x-0 top-0 h-1/2 bg-paper-50"
            animate={reduce ? undefined : { y: ['-100%', '200%'] }} transition={{ duration: 2.2, repeat: Infinity, ease: 'easeInOut' }} />
        </span>
        <p className="text-center text-[11px] font-semibold uppercase leading-relaxed tracking-[0.14em] text-paper-100">
          {t('brand.name')}<br />{t('opening.tagline')}
        </p>
      </div>
    </section>
  );
}
