import { motion, useMotionValue, useReducedMotion, useSpring, useTransform } from 'motion/react';
import type { MouseEvent, ReactNode } from 'react';
import { useI18n } from '../i18n';
import { Reveal } from './Reveal';

// Photographs: Unsplash (free licence). Labour ward: a mother holds her
// newborn skin to skin; nurse: a ward nurse; newborn: asleep in his
// mother's arms. See public/photos/CREDITS.md.
const CARDS = [
  { photo: '/photos/labour-ward.jpg', title: 'people.cardTitle', example: 'people.cardExample', unlocks: 'people.cardUnlocks', tall: true },
  { photo: '/photos/nurse.jpg', title: 'people.card2Title', example: 'people.card2Example', unlocks: 'people.card2Unlocks' },
  { photo: '/photos/newborn.jpg', title: 'people.card3Title', example: 'people.card3Example', unlocks: 'people.card3Unlocks' },
] as const;

/** Who Pehli Saans is for, shown in photographs with what it unlocks for them. */
export function People() {
  const { t } = useI18n();
  return (
    <section aria-label={t('people.title')} className="bg-[#121012] py-24 text-paper-50 sm:py-28">
      <div className="mx-auto max-w-[1320px] px-5 sm:px-8">
        <Reveal>
          <p className="eyebrow text-marigold-300">{t('people.eyebrow')}</p>
          <h2 className="mt-4 max-w-[18ch] font-display text-[clamp(2.4rem,5vw,4.2rem)] leading-[0.95]">{t('people.title')}</h2>
          <p className="mt-5 max-w-[46ch] text-lg leading-relaxed text-paper-300">{t('people.subtitle')}</p>
        </Reveal>

        <div className="mt-12 grid grid-cols-1 gap-5 md:grid-cols-[1.25fr_1fr] md:grid-rows-2">
          {CARDS.map((c, i) => (
            <Reveal key={c.photo} delay={i * 0.08} className={'tall' in c ? 'md:row-span-2' : ''}>
              <Tilt className={`group relative isolate h-full overflow-hidden rounded-[28px] bg-plum-900 ${'tall' in c ? 'min-h-[520px]' : 'min-h-[300px]'}`}
                photo={c.photo}>
                <div className="absolute inset-0 -z-10 bg-gradient-to-t from-black/45 via-transparent to-transparent" />
                <div className="absolute inset-x-3 bottom-3 rounded-2xl bg-[#fffdf2] p-4 text-plum-950 shadow-xl transition duration-500 [transform:translateZ(40px)] sm:inset-x-4 sm:bottom-4">
                  <p className="font-display text-2xl leading-none">{t(c.title)}</p>
                  <p className="mt-1.5 text-sm"><em className="font-display">e.g.</em> {t(c.example)}</p>
                  <p className="mt-3 rounded-xl bg-[#f6dcf2] px-3 py-2 text-sm">
                    <span className="block text-[11px] font-semibold uppercase tracking-[0.18em] text-plum-600">{t('people.unlocks')}</span>
                    {t(c.unlocks)}
                  </p>
                </div>
              </Tilt>
            </Reveal>
          ))}
        </div>
        <p className="mt-4 text-xs text-paper-400">{t('people.photoCredit')}</p>
      </div>
    </section>
  );
}

/** A card that tilts toward the pointer while its photograph drifts the other way. */
function Tilt({ photo, className, children }: { photo: string; className: string; children: ReactNode }) {
  const reduce = useReducedMotion();
  const x = useMotionValue(0);
  const y = useMotionValue(0);
  const sx = useSpring(x, { stiffness: 120, damping: 16 });
  const sy = useSpring(y, { stiffness: 120, damping: 16 });
  const rotateY = useTransform(sx, (v) => v * 8);
  const rotateX = useTransform(sy, (v) => v * -8);
  const imgX = useTransform(sx, (v) => v * -18);
  const imgY = useTransform(sy, (v) => v * -18);
  const move = (e: MouseEvent<HTMLDivElement>) => {
    if (reduce) return;
    const r = e.currentTarget.getBoundingClientRect();
    x.set((e.clientX - r.left) / r.width - 0.5);
    y.set((e.clientY - r.top) / r.height - 0.5);
  };
  return (
    <div className="h-full [perspective:1200px]">
      <motion.div onMouseMove={move} onMouseLeave={() => { x.set(0); y.set(0); }}
        style={{ rotateX, rotateY, transformStyle: 'preserve-3d' }} className={className}>
        <motion.img src={photo} alt="" loading="lazy" style={{ x: imgX, y: imgY, scale: 1.08 }}
          className="absolute inset-0 -z-10 size-full object-cover" />
        {children}
      </motion.div>
    </div>
  );
}
