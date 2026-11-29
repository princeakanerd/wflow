import clsx from 'clsx';
import { forwardRef, useEffect, useRef, type ButtonHTMLAttributes, type ReactNode } from 'react';
import { useI18n } from '../i18n';
import { AlertTriangle, Check, Clock, X } from './icons';

type Variant = 'primary' | 'plum' | 'ghost' | 'outline' | 'danger' | 'ok';
type Size = 'sm' | 'md' | 'lg' | 'xl';

const variants: Record<Variant, string> = {
  primary: 'bg-marigold-500 text-plum-950 hover:bg-marigold-400 shadow-[0_8px_24px_-12px_rgb(229_154_38/0.9)]',
  plum: 'bg-plum-800 text-paper-50 hover:bg-plum-700',
  ghost: 'bg-transparent text-current hover:bg-plum-900/5 dark-hover',
  outline: 'border border-current/25 bg-transparent hover:bg-plum-900/5',
  danger: 'bg-alert text-white hover:brightness-110',
  ok: 'bg-ok text-white hover:brightness-110',
};

const sizes: Record<Size, string> = {
  sm: 'h-9 px-3.5 text-sm gap-1.5 rounded-full',
  md: 'h-11 px-5 text-[0.95rem] gap-2 rounded-full',
  lg: 'h-14 px-7 text-base gap-2.5 rounded-full',
  xl: 'h-16 px-8 text-lg gap-3 rounded-full',
};

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: Variant;
  size?: Size;
  loading?: boolean;
}

export const Button = forwardRef<HTMLButtonElement, ButtonProps>(function Button(
  { variant = 'plum', size = 'md', loading, className, children, disabled, ...rest },
  ref,
) {
  return (
    <button ref={ref} disabled={disabled || loading} aria-busy={loading || undefined}
      className={clsx('inline-flex shrink-0 items-center justify-center font-medium transition-[background,transform,filter] duration-200 active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-50',
        variants[variant], sizes[size], className)}
      {...rest}>
      {loading && <span className="size-4 animate-spin rounded-full border-2 border-current border-t-transparent" aria-hidden="true" />}
      {children}
    </button>
  );
});

export type Tone = 'ok' | 'pending' | 'alert' | 'info' | 'neutral' | 'plum';

const tones: Record<Tone, string> = {
  ok: 'bg-ok-soft text-ok',
  pending: 'bg-pending-soft text-pending',
  alert: 'bg-alert-soft text-alert',
  info: 'bg-info-soft text-info',
  neutral: 'bg-plum-900/[0.06] text-ink-soft dark:bg-white/10 dark:text-paper-200',
  plum: 'bg-plum-800 text-paper-50',
};

const toneIcon: Partial<Record<Tone, ReactNode>> = {
  ok: <Check size={14} />,
  pending: <Clock size={14} />,
  alert: <AlertTriangle size={14} />,
};

/** A status chip: colour always travels with an icon and words (UI-010). */
export function Badge({ tone = 'neutral', children, icon = true, className }: { tone?: Tone; children: ReactNode; icon?: boolean; className?: string }) {
  return (
    <span className={clsx('inline-flex items-center gap-1 rounded-full px-2.5 py-1 text-xs font-semibold leading-none', tones[tone], className)}>
      {icon && toneIcon[tone]}
      {children}
    </span>
  );
}

export function Card({ className, children, as: As = 'section', ...rest }: { className?: string; children: ReactNode; as?: 'section' | 'div' | 'article' | 'aside' } & Record<string, unknown>) {
  return (
    <As className={clsx('rounded-[22px] border border-plum-900/10 bg-white/80 shadow-[0_1px_0_rgb(255_255_255/0.6)_inset,0_20px_50px_-30px_rgb(38_13_31/0.35)] backdrop-blur', className)} {...rest}>
      {children}
    </As>
  );
}

export function SectionTitle({ eyebrow, title, action }: { eyebrow?: string; title: ReactNode; action?: ReactNode }) {
  return (
    <div className="mb-3 flex items-end justify-between gap-3">
      <div>
        {eyebrow && <p className="eyebrow text-plum-500">{eyebrow}</p>}
        <h2 className="font-display text-2xl leading-tight text-plum-900">{title}</h2>
      </div>
      {action}
    </div>
  );
}

export function Empty({ children }: { children: ReactNode }) {
  return <p className="rounded-2xl border border-dashed border-plum-900/15 px-4 py-6 text-center text-sm text-ink-soft">{children}</p>;
}

export function ErrorNote({ children, onDismiss }: { children: ReactNode; onDismiss?: () => void }) {
  const { t } = useI18n();
  return (
    <div role="alert" className="flex items-start gap-2 rounded-2xl bg-alert-soft px-4 py-3 text-sm text-alert">
      <AlertTriangle size={18} className="mt-0.5 shrink-0" />
      <div className="flex-1">{children}</div>
      {onDismiss && (
        <button type="button" onClick={onDismiss} aria-label={t('common.dismiss')} className="rounded-full p-1 hover:bg-alert/10"><X size={16} /></button>
      )}
    </div>
  );
}

/** A native <dialog>: focus trap, Escape and backdrop for free. */
export function Dialog({ open, onClose, title, children, wide }: { open: boolean; onClose: () => void; title: string; children: ReactNode; wide?: boolean }) {
  const { t } = useI18n();
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const d = ref.current;
    if (!d) return;
    if (open && !d.open) d.showModal();
    if (!open && d.open) d.close();
  }, [open]);
  return (
    <dialog ref={ref} onClose={onClose} aria-label={title}
      className={clsx('m-auto w-[calc(100%-2rem)] rounded-[26px] border border-plum-900/10 bg-paper-50 p-0 text-ink shadow-2xl backdrop:bg-plum-950/55 backdrop:backdrop-blur-sm', wide ? 'max-w-3xl' : 'max-w-lg')}>
      {open && (
        <div className="p-6 sm:p-7">
          <div className="mb-5 flex items-start justify-between gap-4">
            <h2 className="font-display text-3xl leading-none text-plum-900">{title}</h2>
            <button type="button" onClick={onClose} className="rounded-full p-2 hover:bg-plum-900/5" aria-label={t('common.close')}><X /></button>
          </div>
          {children}
        </div>
      )}
    </dialog>
  );
}

export function Field({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) {
  return (
    <label className="block">
      <span className="mb-1.5 block text-sm font-semibold text-plum-900">{label}</span>
      {children}
      {hint && <span className="mt-1 block text-xs text-ink-soft">{hint}</span>}
    </label>
  );
}

export const inputClass =
  'h-12 w-full rounded-2xl border border-plum-900/15 bg-white px-4 text-base text-ink placeholder:text-ink-soft/60 focus:border-plum-500 focus:outline-none focus:ring-4 focus:ring-plum-500/15';
