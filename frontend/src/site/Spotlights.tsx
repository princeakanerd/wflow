import { motion } from 'motion/react';
import { AlertTriangle, Baby, Check, Users } from '../components/icons';
import { useI18n } from '../i18n';
import { Reveal } from './Reveal';

export function SentinelSpotlight() {
  const { t } = useI18n();
  const progress = 0.77;
  const r = 92;
  const c = 2 * Math.PI * r;
  return (
    <section id="sentinel" className="bg-paper-50 py-28 sm:py-36">
      <div className="mx-auto grid grid-cols-1 max-w-[1320px] items-center gap-16 px-5 sm:px-8 lg:grid-cols-2">
        <Reveal>
          <p className="eyebrow text-plum-500">{t('sentinel.eyebrow')}</p>
          <h2 className="mt-4 font-display text-[clamp(2.6rem,5vw,4.4rem)] leading-[0.95] text-plum-900">
            {t('sentinel.titleBefore')} <em>{t('sentinel.titleAccent')}</em> {t('sentinel.titleAfter')}
          </h2>
          <p className="mt-6 max-w-xl text-lg leading-relaxed text-ink-soft">
            {t('sentinel.body')}
          </p>
          <ul className="mt-8 space-y-4">
            {[
              [t('sentinel.1.title'), t('sentinel.1.body')],
              [t('sentinel.2.title'), t('sentinel.2.body')],
              [t('sentinel.3.title'), t('sentinel.3.body')],
            ].map(([k, v], i) => (
              <li key={i} className="flex gap-4">
                <span className="mt-1.5 size-2.5 shrink-0 rounded-full bg-marigold-500" />
                <p><strong className="font-semibold text-plum-900">{k}.</strong> <span className="text-ink-soft">{v}</span></p>
              </li>
            ))}
          </ul>
          <p className="mt-8 text-sm text-ink-soft">{t('sentinel.note')}</p>
        </Reveal>

        <Reveal delay={0.15}>
          <div className="relative mx-auto max-w-[520px] rounded-[32px] bg-white p-8 shadow-[0_40px_100px_-50px_rgb(38_13_31/0.5)] ring-1 ring-plum-900/5 sm:p-10">
            <div className="flex items-center justify-between">
              <p className="eyebrow text-plum-500">{t('sentinel.cardMeta')}</p>
              <span className="rounded-full bg-pending-soft px-3 py-1 text-xs font-semibold text-pending">{t('sentinel.watch')}</span>
            </div>
            <div className="relative mx-auto mt-6 grid size-[260px] place-items-center">
              <svg viewBox="0 0 220 220" className="absolute inset-0 -rotate-90" aria-hidden="true">
                <circle cx="110" cy="110" r={r} fill="none" stroke="#efe5d3" strokeWidth="14" />
                <motion.circle cx="110" cy="110" r={r} fill="none" stroke="#e59a26" strokeWidth="14" strokeLinecap="round"
                  strokeDasharray={c} initial={{ strokeDashoffset: c }} whileInView={{ strokeDashoffset: c * (1 - progress) }}
                  viewport={{ once: true }} transition={{ duration: 1.6, ease: [0.22, 1, 0.36, 1] }} />
              </svg>
              <div className="text-center">
                <p className="text-4xl font-semibold tracking-tight text-plum-900">{t('sentinel.remaining')}</p>
                <p className="mx-auto mt-1 max-w-[9rem] text-sm leading-snug text-ink-soft">{t('sentinel.untilThreshold')}</p>
              </div>
            </div>
            <p className="mt-6 text-center text-lg text-plum-900">{t('sentinel.cervixFor')}</p>
            <div className="mt-6">
              <div className="flex h-3 overflow-hidden rounded-full">
                <span className="w-3/4 bg-plum-200" />
                <span className="w-1/4 bg-marigold-400" />
              </div>
              <div className="mt-2 flex justify-between font-mono text-[11px] text-ink-soft">
                <span>{t('sentinel.axisStart')}</span><span>{t('sentinel.axisMid')}</span><span>{t('sentinel.axisEnd')}</span>
              </div>
            </div>
            <p className="mt-6 rounded-2xl bg-paper-100 p-4 text-sm text-ink-soft">
              {t('sentinel.source')}
            </p>
          </div>
        </Reveal>
      </div>
    </section>
  );
}

export function FollowUpSpotlight() {
  const { t, checkIn } = useI18n();
  return (
    <section id="follow-up" className="relative overflow-hidden bg-plum-900 py-28 text-paper-50 sm:py-36">
      <div className="absolute inset-0 bg-[radial-gradient(ellipse_at_80%_20%,rgb(229_154_38/0.14),transparent_55%)]" />
      <div className="relative mx-auto grid grid-cols-1 max-w-[1320px] items-center gap-16 px-5 sm:px-8 lg:grid-cols-[1fr_1.05fr]">
        <Reveal className="order-2 lg:order-1">
          <div className="mx-auto max-w-[360px] rounded-[44px] bg-plum-950 p-3 shadow-2xl">
            <div className="overflow-hidden rounded-[34px] bg-[#efe7dc]">
              <div className="flex items-center gap-3 bg-[#1f5c4b] px-4 pb-3 pt-9 text-white">
                <span className="grid size-9 place-items-center rounded-full bg-white/20 text-sm">DH</span>
                <div className="leading-tight">
                  <p className="text-sm font-semibold">{t('how.hospital')}</p>
                  <p className="text-xs opacity-75">{t('followupSpot.phoneSub')}</p>
                </div>
              </div>
              <div className="space-y-2.5 px-3 py-4 text-[0.9rem] text-ink" dir="ltr" lang="hi">
                <Msg>नमस्ते Sunita। District Hospital Sitapur आपका और आपके बच्चे का हाल पूछ रहा है। कृपया हाँ या नहीं में जवाब दें।<br /><br />क्या आपको बहुत खून आ रहा है?</Msg>
                <div className="flex gap-2 pl-1">
                  <span className="rounded-xl bg-white px-4 py-2 text-[#1f5c4b] shadow-sm">हाँ</span>
                  <span className="rounded-xl bg-white px-4 py-2 text-[#1f5c4b] shadow-sm">नहीं</span>
                </div>
                <Msg mine>हाँ</Msg>
                <Msg>कृपया अभी अस्पताल आएँ या एम्बुलेंस के लिए 108 पर कॉल करें। आपकी आशा को बता दिया गया है।</Msg>
              </div>
            </div>
          </div>
        </Reveal>

        <Reveal className="order-1 lg:order-2">
          <p className="eyebrow text-marigold-300">{t('followupSpot.eyebrow')}</p>
          <h2 className="mt-4 font-display text-[clamp(2.6rem,5vw,4.4rem)] leading-[0.95]">
            {t('followupSpot.title')}
          </h2>
          <p className="mt-6 max-w-xl text-lg leading-relaxed text-paper-200">
            {t('followupSpot.body')}
          </p>
          <div className="mt-8 flex flex-wrap gap-2">
            {(['24h', '48h', 'day7', 'week6'] as const).map((k, i) => (
              <span key={k} className="flex items-center gap-2 rounded-full border border-white/15 px-4 py-2 text-sm">
                <span className="font-mono text-marigold-300">0{i + 1}</span>{checkIn(k)}
              </span>
            ))}
          </div>
          <div className="mt-8 max-w-md rounded-3xl bg-paper-50 p-5 text-ink shadow-2xl">
            <div className="flex items-center justify-between">
              <span className="inline-flex items-center gap-1.5 rounded-full bg-alert-soft px-3 py-1 text-xs font-semibold text-alert"><AlertTriangle size={14} /> {t('followupSpot.urgent')}</span>
              <span className="font-mono text-xs text-ink-soft">{t('followupSpot.ashaTaskNow')}</span>
            </div>
            <p className="mt-3 flex items-center gap-2 font-semibold text-plum-900"><Users size={18} /> Kamla · Mahmudabad</p>
            <p className="mt-1 text-sm text-ink-soft">{t('followupSpot.ashaDesc')}</p>
          </div>
          <p className="mt-6 text-sm text-paper-300">
            {t('followupSpot.footnote')}
          </p>
        </Reveal>
      </div>
    </section>
  );
}

function Msg({ children, mine }: { children: React.ReactNode; mine?: boolean }) {
  return (
    <p className={mine ? 'ml-auto w-fit max-w-[80%] rounded-2xl rounded-tr-md bg-[#d9fdd3] px-3.5 py-2 shadow-sm' : 'max-w-[88%] rounded-2xl rounded-tl-md bg-white px-3.5 py-2 shadow-sm'}>
      {children}
    </p>
  );
}

export function InteropSpotlight() {
  const { t } = useI18n();
  return (
    <section id="interop" className="bg-paper-100 py-28 sm:py-36">
      <div className="mx-auto max-w-[1320px] px-5 sm:px-8">
        <Reveal>
          <p className="eyebrow text-plum-500">{t('interop.eyebrow')}</p>
          <h2 className="mt-4 max-w-4xl font-display text-[clamp(2.6rem,5vw,4.4rem)] leading-[0.95] text-plum-900">
            {t('interop.title')}
          </h2>
        </Reveal>
        <div className="mt-14 grid grid-cols-1 gap-6 lg:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
          <Reveal className="flex flex-col gap-6">
            <div className="rounded-[28px] bg-gradient-to-br from-plum-800 to-plum-950 p-7 text-paper-50 shadow-xl">
              <p className="eyebrow text-marigold-300">{t('interop.abhaTitle')}</p>
              <p className="mt-6 font-mono text-2xl tracking-wider" dir="ltr">••-••••-••••-0123</p>
              <p className="mt-1 text-paper-300" dir="ltr">meena.devi@abdm</p>
              <div className="mt-6 flex items-center justify-between text-sm">
                <span>Meena · 28</span>
                <span className="rounded-full bg-white/10 px-3 py-1 text-xs">{t('interop.selfDeclared')}</span>
              </div>
            </div>
            <div className="rounded-[28px] bg-white p-7 shadow-sm">
              <p className="eyebrow text-plum-500">{t('interop.linkedTitle')}</p>
              <div className="mt-5 flex flex-wrap items-center justify-between gap-2 text-sm">
                <Node>{t('interop.patientNode')}</Node>
                <span className="hidden h-px min-w-4 flex-1 bg-plum-300 sm:block" />
                <Node>{t('interop.relatedNode')}</Node>
                <span className="hidden h-px min-w-4 flex-1 bg-plum-300 sm:block" />
                <Node icon><Baby size={16} /> {t('interop.newbornNode')}</Node>
              </div>
              <p className="mt-5 text-sm text-ink-soft">{t('interop.linkedBody')}</p>
            </div>
          </Reveal>
          <Reveal delay={0.1}>
            <pre dir="ltr" className="h-full overflow-x-auto rounded-[28px] bg-plum-950 p-7 font-mono text-[13px] leading-relaxed text-paper-200 shadow-xl" aria-label={t('interop.fhirAria')}>
{`{
  "resourceType": "Bundle",
  "type": "document",
  "entry": [
    { "resource": { "resourceType": "Composition",
        "type": { "coding": [{ "system": "http://loinc.org",
                    "code": "15508-5",
                    "display": "Labor and delivery records" }] } } },
    { "resource": { "resourceType": "Patient",
        "identifier": [{ "system": "https://healthid.ndhm.gov.in",
                         "value": "91-2345-6789-0123" }] } },
    { "resource": { "resourceType": "Observation",
        "code": { "coding": [{ "system": "http://loinc.org",
                    "code": "55283-6", "display": "Fetal Heart rate" }] },
        "valueQuantity": { "value": 140, "code": "/min" } } }
  ]
}`}
            </pre>
          </Reveal>
        </div>
        <div className="mt-6 grid grid-cols-1 gap-4 sm:grid-cols-3">
          {[
            [t('interop.1.title'), t('interop.1.body')],
            [t('interop.2.title'), t('interop.2.body')],
            [t('interop.3.title'), t('interop.3.body')],
          ].map(([k, v], i) => (
            <Reveal key={i} className="rounded-3xl border border-plum-900/10 bg-paper-50 p-6">
              <p className="flex items-center gap-2 font-semibold text-plum-900"><Check size={18} className="text-ok" /> {k}</p>
              <p className="mt-2 text-sm text-ink-soft">{v}</p>
            </Reveal>
          ))}
        </div>
      </div>
    </section>
  );
}

function Node({ children, icon }: { children: React.ReactNode; icon?: boolean }) {
  return (
    <span className={'inline-flex shrink-0 items-center gap-1.5 rounded-full px-3 py-2 font-medium ' + (icon ? 'bg-marigold-300 text-plum-950' : 'bg-plum-900/5 text-plum-900')}>
      {children}
    </span>
  );
}
