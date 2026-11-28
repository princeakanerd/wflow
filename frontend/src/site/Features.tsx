import clsx from 'clsx';
import type { ReactNode } from 'react';
import { Chat, Clipboard, Globe, Link as LinkIcon, Shield, Speaker, Sparkle, WifiOff } from '../components/icons';
import { LOCALES } from '../lib/format';
import { Reveal } from './Reveal';

export function Features() {
  return (
    <section className="relative overflow-hidden bg-plum-950 py-28 text-paper-50 sm:py-36" aria-labelledby="features-title">
      <div className="grid-paper-dark absolute inset-0 opacity-40" />
      <div className="relative mx-auto max-w-[1320px] px-5 sm:px-8">
        <Reveal>
          <p className="eyebrow text-marigold-300">One product, the whole journey</p>
          <h2 id="features-title" className="mt-4 max-w-4xl font-display text-[clamp(2.6rem,5.5vw,4.6rem)] leading-[0.95]">
            From the first contraction to the sixth week at home.
          </h2>
        </Reveal>

        <div className="mt-16 grid grid-cols-1 gap-4 md:grid-cols-6">
          <Tile className="md:col-span-3 md:row-span-2" icon={<Globe />} title="Fifteen languages, one chart"
            body="Commands, read-backs, alerts, handover and counselling work in all fifteen, typed, spoken or dictated with Wispr Flow. Hindi and English speech is validated on recorded audio; in the other thirteen, every spoken value is read back digit by digit until their recordings pass the same gate.">
            <div className="mt-8 flex flex-wrap gap-2">
              {LOCALES.map((l) => (
                <span key={l.locale} lang={l.locale} className="rounded-full border border-white/15 bg-white/5 px-3.5 py-2 text-lg">{l.native}</span>
              ))}
            </div>
          </Tile>
          <Tile className="md:col-span-3" icon={<Clipboard />} title="WHO Labour Care Guide, exactly"
            body="Deterministic rules with exact boundaries: 110 is normal, 109 is not. Rules live as data with their sources, never inside a model.">
            <dl className="mt-6 grid grid-cols-2 gap-x-6 gap-y-2 font-mono text-[13px] text-paper-200">
              {[['FHR', '<110 or ≥160'], ['Pulse', '<60 or ≥120'], ['BP', '≥140 / ≥90'], ['Temp', '≥37.5 °C'], ['Contractions', '≤2 or >5'], ['Cervix 6 cm', '≥5 h no change']].map(([k, v]) => (
                <div key={k} className="flex justify-between border-b border-white/10 pb-1.5"><dt>{k}</dt><dd className="text-marigold-300">{v}</dd></div>
              ))}
            </dl>
          </Tile>
          <Tile className="md:col-span-3" icon={<WifiOff />} title="Loud rooms, weak networks"
            body="On-device noise suppression and echo cancellation clean the voice before it leaves the phone. Without network, confirmed entries wait in an offline outbox and sync later: queued, synced and conflicted are shown separately." />
          <Tile className="md:col-span-2" icon={<Sparkle />} title="Labour Sentinel"
            body="Counts down to every time-based review threshold and prepares the referral packet before it is needed." />
          <Tile className="md:col-span-2" icon={<Chat />} title="Postpartum follow-up"
            body="Danger-sign check-ins at 24 h, 48 h, day 7 and week 6, on WhatsApp, in the mother's language." />
          <Tile className="md:col-span-2" icon={<LinkIcon />} title="ABHA & FHIR R4"
            body="The chart travels: an HL7 FHIR document with mother and newborn linked, under her ABHA." />
          <Tile className="md:col-span-3" icon={<Speaker />} title="For blind and low-vision staff"
            body="Any view can be narrated chunk by chunk, faster or slower, with distinct earcons for confirmed, cancelled and alert." />
          <Tile className="md:col-span-3" icon={<Shield />} title="Audit-ready for LaQshya"
            body="Every entry, correction, alert and action carries who, when, which device and the source. Corrections never erase history." />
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
