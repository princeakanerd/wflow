import { useEffect, useState, useSyncExternalStore } from 'react';

interface VoiceGlowState {
  active: boolean;
  level: number;
}

let state: VoiceGlowState = { active: false, level: 0 };
const listeners = new Set<() => void>();

function emit() {
  for (const fn of listeners) fn();
}

/** Activates or updates the Siri swirling rounded-rectangle border glow. */
export function setVoiceGlow(active: boolean, level = 0): void {
  const clamped = Math.max(0, Math.min(1, level));
  if (state.active === active && Math.abs(state.level - clamped) < 0.02) return;
  state = { active, level: active ? clamped : 0 };
  emit();
}

function subscribe(fn: () => void) {
  listeners.add(fn);
  return () => {
    listeners.delete(fn);
  };
}

function getSnapshot() {
  return state;
}

/**
 * Thick rounded-rectangle swirling rainbow border around the screen,
 * matching the smooth gradient + soft blur halo around the active mic orb.
 */
export function SiriEdgeGlow() {
  const { active, level } = useSyncExternalStore(subscribe, getSnapshot, getSnapshot);
  const auraOpacity = active ? Math.min(0.85, 0.58 + level * 0.27) : 0;
  // Mounted only while the mic listens (plus the fade-out): an invisible,
  // always-running full-screen blurred swirl repainted the whole page every
  // frame and made scrolling choppy.
  const [mounted, setMounted] = useState(active);
  if (active && !mounted) setMounted(true);
  useEffect(() => {
    if (active) return;
    const id = window.setTimeout(() => setMounted(false), 350);
    return () => window.clearTimeout(id);
  }, [active]);
  if (!mounted && !active) return null;

  return (
    <div
      aria-hidden="true"
      data-siri-glow={active ? 'active' : 'idle'}
      className="no-print pointer-events-none fixed inset-0 z-[100] overflow-hidden transition-opacity duration-300 ease-out"
      style={{ opacity: active ? 1 : 0 }}
    >
      {/* Soft blur halo behind the thick rounded-rectangle border */}
      <div
        className="siri-edge-aura absolute inset-1 transition-opacity duration-150"
        style={{ opacity: auraOpacity }}
      />
      {/* Thick rounded-rectangle swirling rainbow border */}
      <div className="siri-edge-ring absolute inset-1.5 opacity-95" />
    </div>
  );
}
