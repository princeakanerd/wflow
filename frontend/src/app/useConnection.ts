import { useEffect, useState } from 'react';
import { post } from '../lib/api';
import { flush, list, subscribe, type OutboxItem, type SyncResult } from '../lib/outbox';

/** Online state plus the offline outbox, flushed whenever the network returns. */
export function useConnection() {
  const [online, setOnline] = useState(() => navigator.onLine);
  const [items, setItems] = useState<OutboxItem[]>([]);

  useEffect(() => {
    let alive = true;
    const refresh = () => void list().then((l) => alive && setItems(l)).catch(() => {});
    const sync = () =>
      void flush(async (events) => (await post<{ results: SyncResult[] }>('/sync', { events })).results)
        .catch(() => {})
        .finally(refresh);
    const up = () => {
      setOnline(true);
      sync();
    };
    const down = () => setOnline(false);
    window.addEventListener('online', up);
    window.addEventListener('offline', down);
    const stop = subscribe(refresh);
    refresh();
    if (navigator.onLine) sync();
    const timer = setInterval(() => navigator.onLine && sync(), 20_000);
    return () => {
      alive = false;
      window.removeEventListener('online', up);
      window.removeEventListener('offline', down);
      stop();
      clearInterval(timer);
    };
  }, []);

  return {
    online,
    queued: items.filter((i) => i.status === 'queued').length,
    problems: items.filter((i) => i.status === 'conflicted' || i.status === 'failed'),
    items,
  };
}
