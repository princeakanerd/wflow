import { useEffect, useRef, useState } from 'react';
import { useI18n } from '../i18n';
import { pick } from '../lib/format';
import { useInsights, useNotifications } from '../lib/queries';
import { freshNotices, notificationsSupported, show, type Notice } from '../lib/systemNotify';
import type { Locale } from '../lib/types';

const KEY = 'pehli.notify';

/** Raises new review alerts and referral packets as system notifications
 * while the tab is hidden [BFR-SEN-06]. Returns the toggle state. */
export function useSystemNotifications(language: Locale) {
  const { t } = useI18n();
  const supported = notificationsSupported();
  const [enabled, setEnabled] = useState(() => supported && Notification.permission === 'granted' && localStorage.getItem(KEY) === 'true');
  const notes = useNotifications();
  const insights = useInsights();
  const seen = useRef<Set<string> | null>(null);

  useEffect(() => {
    if (!notes.data || !insights.data) return;
    const list: Notice[] = [
      ...notes.data.alerts.map((a) => ({ id: `alert:${a.alertId}`, title: t('notify.reviewNow', { bed: a.bed }), body: pick(a.messages, language), lang: language })),
      ...insights.data.insights.filter((i) => i.code === 'REFERRAL_READY').map((i) => ({
        id: `referral:${i.encounterId}:${(i.alertIds ?? []).join(',')}`, title: t('notify.referralReady', { bed: i.bed }), body: pick(i.messages, language), lang: language })),
    ];
    // What is already on screen when the app opens is not news.
    if (seen.current === null) {
      seen.current = new Set(list.map((n) => n.id));
      return;
    }
    const fresh = freshNotices(seen.current, list);
    if (enabled && fresh.length > 0 && document.visibilityState === 'hidden') void show(fresh);
  }, [notes.data, insights.data, enabled, language, t]);

  const toggle = async () => {
    if (!supported) return;
    if (enabled) {
      localStorage.setItem(KEY, 'false');
      setEnabled(false);
      return;
    }
    const permission = Notification.permission === 'default' ? await Notification.requestPermission() : Notification.permission;
    const on = permission === 'granted';
    localStorage.setItem(KEY, String(on));
    setEnabled(on);
  };
  return { supported, enabled, denied: supported && Notification.permission === 'denied', toggle };
}
