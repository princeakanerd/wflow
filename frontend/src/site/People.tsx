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
            <Reveal key={c.photo} delay={i * 0.08}
              className={`group relative isolate overflow-hidden rounded-[28px] bg-plum-900 ${'tall' in c ? 'min-h-[520px] md:row-span-2' : 'min-h-[300px]'}`}>
              <img src={c.photo} alt="" loading="lazy"
                className="absolute inset-0 -z-10 size-full object-cover transition duration-700 group-hover:scale-[1.04]" />
              <div className="absolute inset-0 -z-10 bg-gradient-to-t from-black/45 via-transparent to-transparent" />
              <div className="absolute inset-x-3 bottom-3 rounded-2xl bg-[#fffdf2] p-4 text-plum-950 shadow-xl sm:inset-x-4 sm:bottom-4">
                <p className="font-display text-2xl leading-none">{t(c.title)}</p>
                <p className="mt-1.5 text-sm"><em className="font-display">e.g.</em> {t(c.example)}</p>
                <p className="mt-3 rounded-xl bg-[#f6dcf2] px-3 py-2 text-sm">
                  <span className="block text-[11px] font-semibold uppercase tracking-[0.18em] text-plum-600">{t('people.unlocks')}</span>
                  {t(c.unlocks)}
                </p>
              </div>
            </Reveal>
          ))}
        </div>
        <p className="mt-4 text-xs text-paper-400">{t('people.photoCredit')}</p>
      </div>
    </section>
  );
}
