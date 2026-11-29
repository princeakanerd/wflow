import clsx from 'clsx';
import { AnimatePresence, motion, useReducedMotion } from 'motion/react';
import { useState, type ReactNode } from 'react';
import { AlertTriangle, Check, Chat, Clock, Mic, Speaker } from '../components/icons';
import { useI18n } from '../i18n';

export function HowItWorks() {
  const { t } = useI18n();
  const [active, setActive] = useState(0);
  // MotionConfig's reducedMotion="user" stops movement but still fades;
  // readers who ask for reduced motion get an instant swap instead.
  const reduce = useReducedMotion();

  const steps: { title: string; body: string; screen: ReactNode }[] = [
    {
      title: t('how.1.title'),
      body: t('how.1.body'),
      screen: (
        <PhoneScreen label={t('how.1.label')} hospital={t('how.hospital')}>
          <Bubble from="nurse" spokenLabel={t('how.spokenAloud')}>Bed teen, dhadkan ek sau chalis, teen contraction, chaalis second</Bubble>
          <Listening />
        </PhoneScreen>
      ),
    },
    {
      title: t('how.2.title'),
      body: t('how.2.body'),
      screen: (
        <PhoneScreen label={t('how.2.label')} hospital={t('how.hospital')}>
          <Bubble from="nurse" spokenLabel={t('how.spokenAloud')}>Bed teen, dhadkan ek sau chalis…</Bubble>
          <Bubble from="app" icon={<Speaker size={16} />} spokenLabel={t('how.spokenAloud')}>
            {t('how.2.reply')}
          </Bubble>
          <Chip tone="pending">{t('how.2.chip')}</Chip>
        </PhoneScreen>
      ),
    },
    {
      title: t('how.3.title'),
      body: t('how.3.body'),
      screen: (
        <PhoneScreen label={t('how.3.label')} hospital={t('how.hospital')}>
          <Bubble from="nurse" spokenLabel={t('how.spokenAloud')}>Haan</Bubble>
          <Chip tone="ok">{t('how.3.chip')}</Chip>
          <MiniChart />
        </PhoneScreen>
      ),
    },
    {
      title: t('how.4.title'),
      body: t('how.4.body'),
      screen: (
        <PhoneScreen label={t('how.4.label')} hospital={t('how.hospital')} alert>
          <Bubble from="app" icon={<AlertTriangle size={16} />} alert spokenLabel={t('how.spokenAloud')}>
            {t('hero.demoReply3')}
          </Bubble>
          <Bubble from="nurse" spokenLabel={t('how.spokenAloud')}>Doctor ko bata diya</Bubble>
          <Chip tone="ok">{t('how.4.chip')}</Chip>
        </PhoneScreen>
      ),
    },
    {
      title: t('how.5.title'),
      body: t('how.5.body'),
      screen: (
        <PhoneScreen label={t('how.5.label')} hospital={t('how.hospital')}>
          <div className="rounded-2xl bg-plum-900/5 p-3">
            <p className="eyebrow text-plum-500">{t('how.5.bedCountdown')}</p>
            <p className="mt-1 text-sm text-plum-900">{t('how.5.cervixText')}</p>
            <div className="mt-2 h-2 overflow-hidden rounded-full bg-plum-900/10"><div className="h-full w-[77%] rounded-full bg-marigold-500" /></div>
          </div>
          <Bubble from="app" icon={<Chat size={16} />} spokenLabel={t('how.spokenAloud')}>{t('how.5.whatsapp')}</Bubble>
        </PhoneScreen>
      ),
    },
  ];

  return (
    <section id="how" className="relative bg-paper-100 py-28 sm:py-36">
      <div className="mx-auto max-w-[1320px] px-5 sm:px-8">
        <p className="eyebrow text-plum-500">{t('how.eyebrow')}</p>
        <h2 className="mt-4 max-w-3xl font-display text-[clamp(2.6rem,5.5vw,4.6rem)] leading-[0.95] text-plum-900">
          {t('how.titleBefore')} <em>{t('how.titleAccent')}</em>
        </h2>

        <div className="mt-16 grid grid-cols-1 gap-16 lg:grid-cols-[minmax(0,420px)_1fr]">
          <div className="hidden lg:block">
            <div className="sticky top-28">
              <Phone>
                <AnimatePresence mode="wait">
                  <motion.div key={active} className="h-full" initial={reduce ? false : { opacity: 0, y: 16 }} animate={{ opacity: 1, y: 0 }}
                    exit={reduce ? { opacity: 1 } : { opacity: 0, y: -16 }} transition={{ duration: reduce ? 0 : 0.4 }}>
                    {steps[active]!.screen}
                  </motion.div>
                </AnimatePresence>
              </Phone>
            </div>
          </div>

          <ol className="space-y-6 lg:space-y-[28vh] lg:pb-[20vh] lg:pt-[8vh]">
            {steps.map((s, i) => (
              <motion.li key={i} onViewportEnter={() => setActive(i)} viewport={{ amount: 0.6 }}
                className={clsx('rounded-[28px] p-7 transition-colors duration-500 sm:p-9', active === i ? 'bg-white shadow-[0_30px_70px_-45px_rgb(38_13_31/0.6)]' : 'bg-transparent')}>
                <span className="font-mono text-sm text-marigold-700">0{i + 1}</span>
                <h3 className="mt-3 font-display text-4xl leading-tight text-plum-900">{s.title}</h3>
                <p className="mt-4 max-w-xl text-lg leading-relaxed text-ink-soft">{s.body}</p>
                <div className="mt-6 lg:hidden"><Phone compact>{s.screen}</Phone></div>
              </motion.li>
            ))}
          </ol>
        </div>
      </div>
    </section>
  );
}

function Phone({ children, compact }: { children: ReactNode; compact?: boolean }) {
  return (
    <div className={clsx('mx-auto rounded-[46px] bg-plum-950 p-3 shadow-[0_60px_120px_-50px_rgb(23_7_18/0.9)]', compact ? 'max-w-[340px]' : 'w-full max-w-[380px]')}>
      <div className={clsx('relative overflow-hidden rounded-[36px] bg-paper-50', compact ? 'h-[420px]' : 'h-[600px]')}>
        <div className="absolute left-1/2 top-2.5 h-6 w-24 -translate-x-1/2 rounded-full bg-plum-950" />
        {children}
      </div>
    </div>
  );
}

function PhoneScreen({ label, hospital, children, alert }: { label: string; hospital: string; children: ReactNode; alert?: boolean }) {
  return (
    <div className={clsx('flex h-full flex-col gap-3 px-5 pb-6 pt-14', alert && 'bg-alert-soft')}>
      <div className="flex items-center justify-between text-xs text-ink-soft">
        <span className="font-semibold text-plum-800">{hospital}</span>
        <span className="flex items-center gap-1 font-mono" dir="ltr"><Clock size={12} /> 10:42</span>
      </div>
      <p className="eyebrow text-plum-500">{label}</p>
      <div className="flex flex-1 flex-col justify-end gap-3">{children}</div>
    </div>
  );
}

function Bubble({ from, children, icon, alert, spokenLabel }: { from: 'nurse' | 'app'; children: ReactNode; icon?: ReactNode; alert?: boolean; spokenLabel: string }) {
  return (
    <div className={clsx('max-w-[90%] rounded-[20px] px-4 py-3 text-[0.95rem] leading-snug',
      from === 'nurse' ? 'self-end rounded-br-md bg-plum-800 text-paper-50' : alert ? 'rounded-bl-md bg-alert text-white' : 'rounded-bl-md bg-white text-plum-900 shadow-sm')}>
      {icon && <span className="mb-1 flex items-center gap-1.5 text-xs opacity-80">{icon} {spokenLabel}</span>}
      {children}
    </div>
  );
}

function Chip({ tone, children }: { tone: 'ok' | 'pending'; children: ReactNode }) {
  return (
    <span className={clsx('inline-flex items-center gap-2 self-center rounded-full px-3.5 py-2 text-sm font-medium', tone === 'ok' ? 'bg-ok text-white' : 'bg-marigold-300 text-plum-950')}>
      {tone === 'ok' ? <Check size={16} /> : <Clock size={16} />}
      {children}
    </span>
  );
}

function Listening() {
  return (
    <div className="flex items-center justify-center gap-3 rounded-full bg-plum-900/5 py-3">
      <span className="grid size-11 animate-pulse-ring place-items-center rounded-full bg-marigold-500 text-plum-950"><Mic /></span>
      <span className="flex h-6 items-end gap-1" aria-hidden="true">
        {[8, 18, 12, 22, 10, 16, 6].map((h, i) => (
          <span key={i} className="w-1 rounded-full bg-plum-500" style={{ height: h, animation: `breathe ${0.9 + i * 0.12}s ease-in-out infinite` }} />
        ))}
      </span>
    </div>
  );
}

function MiniChart() {
  const pts = [138, 142, 136, 144, 141, 140];
  const d = pts.map((v, i) => `${i ? 'L' : 'M'}${10 + i * 52} ${80 - (v - 120) * 2.2}`).join(' ');
  return (
    <svg viewBox="0 0 280 100" direction="ltr" className="grid-paper w-full rounded-2xl bg-white" aria-hidden="true">
      <rect x="0" y={80 - 40 * 2.2} width="280" height={(160 - 110) * 2.2} fill="#7d43a0" opacity="0.08" />
      <path d={d} fill="none" stroke="#7d43a0" strokeWidth="2" strokeLinejoin="round" />
      {pts.map((v, i) => <circle key={i} cx={10 + i * 52} cy={80 - (v - 120) * 2.2} r={i === pts.length - 1 ? 6 : 4} fill="#7d43a0" stroke="#fff" strokeWidth="2" />)}
    </svg>
  );
}
