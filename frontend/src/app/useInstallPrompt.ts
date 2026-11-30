import { useEffect, useState } from 'react';

/** The event Chromium browsers fire when the ward app can be installed. */
interface BeforeInstallPromptEvent extends Event {
  prompt: () => Promise<void>;
  userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>;
}

/**
 * Offers "Install app" where the browser allows it (Chrome, Edge, Android),
 * so the ward runs as its own window with its own icon, offline shell and
 * alert notifications. Nothing is offered once it runs installed.
 */
export function useInstallPrompt() {
  const [event, setEvent] = useState<BeforeInstallPromptEvent | null>(null);
  const [installed, setInstalled] = useState(
    () => typeof window !== 'undefined' && window.matchMedia?.('(display-mode: standalone)').matches,
  );

  useEffect(() => {
    const offer = (e: Event) => {
      e.preventDefault(); // keep the browser's mini-infobar away; the button asks instead
      setEvent(e as BeforeInstallPromptEvent);
    };
    const done = () => {
      setInstalled(true);
      setEvent(null);
    };
    window.addEventListener('beforeinstallprompt', offer);
    window.addEventListener('appinstalled', done);
    return () => {
      window.removeEventListener('beforeinstallprompt', offer);
      window.removeEventListener('appinstalled', done);
    };
  }, []);

  return {
    available: !installed && event !== null,
    install: async () => {
      if (!event) return;
      await event.prompt();
      const { outcome } = await event.userChoice;
      if (outcome === 'accepted') setInstalled(true);
      setEvent(null);
    },
  };
}
