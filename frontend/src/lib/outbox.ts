// Offline-first outbox (requirements §21, UI-007). An entry the nurse confirms
// on this device while the ward server is unreachable is kept in IndexedDB
// and replayed through POST /sync as an "offline-record" event. Each event
// keeps its idempotency key, so a replay after a dropped response is safe.
// The UI shows queued / synced / conflicted / failed separately: a green tick
// never claims the server has the entry when it does not.

import type { ObservationInputLike } from './voice-types';

export type OutboxStatus = 'queued' | 'synced' | 'conflicted' | 'failed';

export interface OfflineEntry {
  bed: number;
  encounterId: string;
  assignmentId: string;
  expectedRevision: number;
  observedAt: string;
  observations: ObservationInputLike[];
}

export interface OfflineRecord {
  sessionId: string;
  capturedAt: string;
  confirmedAt: string;
  entries: OfflineEntry[];
  verifiedExceptions?: boolean;
}

export interface OutboxItem {
  key: string;
  createdAt: string;
  status: OutboxStatus;
  summary: string;
  body: OfflineRecord;
  error?: string;
}

export interface SyncResult {
  key: string;
  status: 'acknowledged' | 'rejected' | 'conflict';
  error?: { code: string; message: string };
}

const DB = 'pehli-saans';
const STORE = 'outbox';

function open(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB, 1);
    req.onupgradeneeded = () => {
      if (!req.result.objectStoreNames.contains(STORE)) req.result.createObjectStore(STORE, { keyPath: 'key' });
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
  });
}

async function tx<T>(mode: IDBTransactionMode, run: (store: IDBObjectStore) => IDBRequest<T> | void): Promise<T | undefined> {
  const db = await open();
  try {
    return await new Promise<T | undefined>((resolve, reject) => {
      const t = db.transaction(STORE, mode);
      const req = run(t.objectStore(STORE));
      t.oncomplete = () => resolve(req ? req.result : undefined);
      t.onerror = () => reject(t.error);
      t.onabort = () => reject(t.error);
    });
  } finally {
    db.close();
  }
}

export async function enqueue(item: Omit<OutboxItem, 'status' | 'createdAt'>): Promise<OutboxItem> {
  const stored: OutboxItem = { ...item, status: 'queued', createdAt: new Date().toISOString() };
  await tx('readwrite', (s) => s.put(stored));
  notify();
  return stored;
}

export async function list(): Promise<OutboxItem[]> {
  const items = (await tx<OutboxItem[]>('readonly', (s) => s.getAll() as IDBRequest<OutboxItem[]>)) ?? [];
  return items.sort((a, b) => a.createdAt.localeCompare(b.createdAt));
}

export async function remove(key: string): Promise<void> {
  await tx('readwrite', (s) => s.delete(key));
  notify();
}

/**
 * Replay every queued item. `send` posts a batch to /sync and returns its
 * per-event results. Network failure leaves items queued for the next try.
 */
export async function flush(send: (events: { key: string; operation: string; body: OfflineRecord }[]) => Promise<SyncResult[]>): Promise<number> {
  const queued = (await list()).filter((i) => i.status === 'queued');
  if (queued.length === 0) return 0;
  const batch = queued.slice(0, 50);
  const results = await send(batch.map((i) => ({ key: i.key, operation: 'offline-record', body: i.body })));
  const byKey = new Map(results.map((r) => [r.key, r]));
  for (const item of batch) {
    const r = byKey.get(item.key);
    if (!r) continue;
    const next: OutboxItem =
      r.status === 'acknowledged'
        ? { ...item, status: 'synced', error: undefined }
        : { ...item, status: r.status === 'conflict' ? 'conflicted' : 'failed', error: r.error?.message };
    await tx('readwrite', (s) => s.put(next));
  }
  notify();
  return batch.length;
}

// A tiny change signal for the UI.
const listeners = new Set<() => void>();
export function subscribe(fn: () => void): () => void {
  listeners.add(fn);
  return () => listeners.delete(fn);
}
function notify() {
  for (const fn of listeners) fn();
}
