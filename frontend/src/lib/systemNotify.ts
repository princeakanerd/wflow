// System notifications [BFR-SEN-06]. The ward screen speaks alerts, but a
// reviewer's dashboard is often a background tab. When the tab is hidden,
// a new review alert or a prepared referral packet is also raised as an
// operating-system notification, once, until someone acts on it. It is
// opt-in: the browser asks the user's permission.

export interface Notice {
  id: string;
  title: string;
  body: string;
  lang?: string;
}

/** Returns notices not seen before and marks them seen. */
export function freshNotices(seen: Set<string>, notices: Notice[]): Notice[] {
  const out: Notice[] = [];
  for (const n of notices) {
    if (!seen.has(n.id)) {
      seen.add(n.id);
      out.push(n);
    }
  }
  return out;
}

export function notificationsSupported(): boolean {
  return typeof window !== 'undefined' && 'Notification' in window;
}

/** Shows notices through the service worker where possible (it survives
 * the tab being throttled), else directly. */
export async function show(notices: Notice[]): Promise<void> {
  if (!notificationsSupported() || Notification.permission !== 'granted') return;
  const registration = 'serviceWorker' in navigator ? await navigator.serviceWorker.getRegistration() : undefined;
  for (const n of notices) {
    const options: NotificationOptions = { body: n.body, tag: n.id, lang: n.lang, requireInteraction: true, icon: '/icon.svg' };
    if (registration) await registration.showNotification(n.title, options);
    else new Notification(n.title, options);
  }
}
