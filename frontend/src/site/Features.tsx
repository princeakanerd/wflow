import clsx from 'clsx';
import type { ReactNode } from 'react';
import { Chat, Clipboard, Globe, Link as LinkIcon, Shield, Speaker, Sparkle, WifiOff } from '../components/icons';
import { useI18n } from '../i18n';
import { LOCALES } from '../lib/format';
import { Reveal } from './Reveal';

export function Features() {
  const { t, fieldShort } = useI18n();
  return (
    <section className="relative overflow-hidden bg-plum-950 py-28 text-paper-50 sm:py-36" aria-labelledby="features-title">
      <div className="grid-paper-dark absolute inset-0 opacity-40" />
      <div className="relative mx-auto max-w-[1320px] px-5 sm:px-8">
        <Reveal>
          <p className="eyebrow text-marigold-300">{t('features.eyebrow')}</p>
          <h2 id="features-title" className="mt-4 max-w-4xl font-display text-[clamp(2.6rem,5.5vw,4.6rem)] leading-[0.95]">
            {t('features.title')}
          </h2>
        </Reveal>

        <div className="mt-16 grid grid-cols-1 gap-4 md:grid-cols-6">
          <Tile className="md:col-span-3 md:row-span-2" icon={<Globe />} title={t('features.1.title')} body={t('features.1.body')}>
            <div className="mt-8 flex flex-wrap gap-2">
              {LOCALES.map((l) => (
                <span key={l.locale} lang={l.locale} className="rounded-full border border-white/15 bg-white/5 px-3.5 py-2 text-lg">{l.native}</span>
              ))}
            </div>
          </Tile>
          <Tile className="md:col-span-3" icon={<Clipboard />} title={t('features.2.title')} body={t('features.2.body')}>
            <dl className="mt-6 grid grid-cols-2 gap-x-6 gap-y-2 font-mono text-[13px] text-paper-200">
              {[
                [fieldShort('fhr'), t('features.limit.fhrVal')],
                [fieldShort('pulse'), t('features.limit.pulseVal')],
                [fieldShort('bp'), t('features.limit.bpVal')],
                [fieldShort('temperature'), t('features.limit.tempVal')],
                [t('field.contractions'), t('features.limit.contractionsVal')],
                [t('features.limit.cervix6'), t('features.limit.cervix6Val')],
              ].map(([k, v], i) => (
                <div key={i} className="flex justify-between border-b border-white/10 pb-1.5"><dt>{k}</dt><dd className="text-marigold-300">{v}</dd></div>
              ))}
            </dl>
          </Tile>
          <Tile className="md:col-span-3" icon={<WifiOff />} title={t('features.3.title')} body={t('features.3.body')} />
          <Tile className="md:col-span-2" icon={<Sparkle />} title={t('features.4.title')} body={t('features.4.body')} />
          <Tile className="md:col-span-2" icon={<Chat />} title={t('features.5.title')} body={t('features.5.body')} />
          <Tile className="md:col-span-2" icon={<LinkIcon />} title={t('features.6.title')} body={t('features.6.body')} />
          <Tile className="md:col-span-3" icon={<Speaker />} title={t('features.7.title')} body={t('features.7.body')} />
          <Tile className="md:col-span-3" icon={<Shield />} title={t('features.8.title')} body={t('features.8.body')} />
        </div>
      </div>
    </section>
  );
}

function Tile({ className, icon, title, body, children }: { className?: string; icon: ReactNode; title: string; body: string; children?: ReactNode }) {
  return (
    <Reveal className={clsx('group relative flex flex-col rounded-[26px] border border-white/10 bg-white/[0.04] p-7 transition-colors duration-500 hover:bg-white/[0.07]', className)}>
      <span className="grid size-11 place-items-center rounded-2xl bg-marigold-500/15 text-marigold-300">{icon}</span>
      <h3 className="mt-6 font-display text-3xl leading-tight">{title}</h3>
      <p className="mt-3 max-w-xl leading-relaxed text-paper-300">{body}</p>
      {children}
    </Reveal>
  );
}
