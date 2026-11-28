import clsx from 'clsx';

/**
 * The breath mark: a single line that rises like a first breath and settles
 * into a heartbeat trace, held inside a soft circle (a mother's embrace).
 */
export function BreathMark({ className, size = 32 }: { className?: string; size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 48 48" className={className} aria-hidden="true">
      <circle cx="24" cy="24" r="21" fill="none" stroke="currentColor" strokeOpacity="0.35" strokeWidth="1.5" />
      <path d="M7 27h8.5l3.2-8 5.6 17 3.8-12.5 2.4 3.5H41" fill="none" stroke="currentColor" strokeWidth="2.6"
        strokeLinecap="round" strokeLinejoin="round" />
      <circle cx="41" cy="27" r="2.6" className="fill-marigold-500" />
    </svg>
  );
}

export function Logo({ className, tone = 'dark' }: { className?: string; tone?: 'dark' | 'light' }) {
  return (
    <span className={clsx('inline-flex items-center gap-2.5', tone === 'light' ? 'text-paper-50' : 'text-plum-800', className)}>
      <BreathMark size={30} />
      <span className="flex flex-col leading-none">
        <span className="font-display text-[1.45rem] tracking-tight">Pehli Saans</span>
        <span className="font-deva text-[0.7rem] opacity-70" lang="hi">पहली साँस</span>
      </span>
    </span>
  );
}
