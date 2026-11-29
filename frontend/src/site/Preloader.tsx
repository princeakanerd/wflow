import { AnimatePresence, motion, useReducedMotion } from 'motion/react';
import { useEffect, useState } from 'react';
import { useI18n } from '../i18n';

const KEY = 'pehli.intro';

/**
 * A first breath: a heartbeat line draws itself, the name appears, and the
 * curtain lifts. Once per session, and never with reduced motion.
 */
export function Preloader() {
  const { t } = useI18n();
  const reduce = useReducedMotion();
  const [show, setShow] = useState(() => {
    try {
      return !sessionStorage.getItem(KEY);
    } catch {
      return false;
    }
  });
  useEffect(() => {
    if (!show) return;
    sessionStorage.setItem(KEY, '1');
    const id = setTimeout(() => setShow(false), reduce ? 0 : 1900);
    return () => clearTimeout(id);
  }, [show, reduce]);

  return (
    <AnimatePresence>
      {show && !reduce && (
        <motion.div
          className="fixed inset-0 z-[100] grid place-items-center bg-plum-950 text-paper-50"
          exit={{ y: '-100%' }}
          transition={{ duration: 0.9, ease: [0.76, 0, 0.24, 1] }}
          aria-hidden="true"
        >
          <div className="flex flex-col items-center">
            <svg viewBox="0 0 420 90" direction="ltr" className="w-[min(80vw,420px)]">
              <motion.path
                d="M0 50h120l14-34 24 74 18-58 12 18h232"
                fill="none"
                stroke="currentColor"
                strokeWidth="2.5"
                strokeLinecap="round"
                strokeLinejoin="round"
                initial={{ pathLength: 0 }}
                animate={{ pathLength: 1 }}
                transition={{ duration: 1.1, ease: 'easeInOut' }}
              />
              <motion.circle cx="420" cy="50" r="5" className="fill-marigold-500" initial={{ scale: 0 }} animate={{ scale: 1 }} transition={{ delay: 1.05 }} />
            </svg>
            <motion.p className="mt-6 font-display text-5xl" initial={{ opacity: 0, y: 12 }} animate={{ opacity: 1, y: 0 }} transition={{ delay: 0.7, duration: 0.7 }}>
              {t('brand.name')}
            </motion.p>
            <motion.p className="mt-1 font-deva text-lg text-marigold-300" initial={{ opacity: 0 }} animate={{ opacity: 1 }} transition={{ delay: 1 }}>
              पहली साँस · {t('brand.firstBreath')}
            </motion.p>
          </div>
        </motion.div>
      )}
    </AnimatePresence>
  );
}
