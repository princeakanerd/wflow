import { COMMUNITY, Portrait } from '../components/Portrait';
import { useI18n } from '../i18n';
import { Reveal } from './Reveal';

/** The people Pehli Saans is for, drawn as one row: hover to meet them. */
export function People() {
  const { t } = useI18n();
  return (
    <section aria-label={t('people.title')} className="relative overflow-hidden rounded-b-[48px] bg-[#121012] pt-24 text-paper-50 sm:rounded-b-[72px] sm:pt-28">
      <div className="mx-auto max-w-[1320px] px-5 sm:px-8">
        <Reveal>
          <p className="eyebrow text-marigold-300">{t('people.eyebrow')}</p>
          <h2 className="mt-4 max-w-[18ch] font-display text-[clamp(2.4rem,5vw,4.2rem)] leading-[0.95]">{t('people.title')}</h2>
          <p className="mt-5 max-w-[46ch] text-lg leading-relaxed text-paper-300">{t('people.subtitle')}</p>
        </Reveal>

        <div className="mt-10 grid grid-cols-1 gap-5 md:grid-cols-[1.1fr_1fr]">
          {/* A scene: the nurse and the mother, in her language. */}
          <Reveal className="relative overflow-hidden rounded-[28px] bg-gradient-to-br from-plum-800 to-plum-950 p-6">
            <div className="flex items-end justify-center gap-0">
              <Portrait s={COMMUNITY[0]!.s} className="h-52 w-auto sm:h-64" />
              <Portrait s={COMMUNITY[1]!.s} className="-ms-6 h-52 w-auto sm:h-64" />
            </div>
            <div className="absolute inset-x-4 bottom-4 rounded-2xl bg-paper-50 p-4 text-plum-950 shadow-xl">
              <p className="font-display text-2xl leading-none">{t('people.cardTitle')}</p>
              <p className="mt-1.5 text-sm"><em className="font-display">e.g.</em> {t('people.cardExample')}</p>
              <p className="mt-3 rounded-xl bg-[#f6dcf2] px-3 py-2 text-sm">
                <span className="block text-[11px] font-semibold uppercase tracking-[0.18em] text-plum-600">{t('people.unlocks')}</span>
                {t('people.cardUnlocks')}
              </p>
            </div>
          </Reveal>
          <Reveal className="grid grid-cols-2 gap-5">
            {COMMUNITY.slice(2, 6).map((p) => (
              <figure key={p.label} className="group relative flex items-end justify-center overflow-hidden rounded-[24px] bg-white/[0.04] pt-6 ring-1 ring-white/10 transition hover:bg-white/[0.08]">
                <Portrait s={p.s} title={p.label} className="h-40 w-auto origin-bottom transition duration-500 group-hover:scale-105 sm:h-48" />
              </figure>
            ))}
          </Reveal>
        </div>
      </div>

      {/* The row of faces, like a crowd at the ward door. */}
      <div className="mt-16 flex items-end justify-center gap-0 overflow-hidden px-4" aria-hidden="true">
        {COMMUNITY.map((p, i) => (
          <Portrait key={i} s={p.s}
            className="-mx-2 h-28 w-auto shrink-0 origin-bottom transition duration-300 hover:-translate-y-2 hover:scale-110 sm:h-40" />
        ))}
      </div>
    </section>
  );
}
