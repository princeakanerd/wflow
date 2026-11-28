import { IDBFactory } from 'fake-indexeddb';
import { enqueue, flush, list, remove, subscribe } from './outbox';

const body = {
  sessionId: 'offline-1',
  capturedAt: '2026-11-27T05:10:00.000Z',
  confirmedAt: '2026-11-27T05:10:05.000Z',
  entries: [{ bed: 3, encounterId: 'e', assignmentId: 'a', expectedRevision: 1, observedAt: '2026-11-27T05:10:00.000Z',
    observations: [{ field: 'fhr', value: 140 }] }],
};

beforeEach(() => {
  globalThis.indexedDB = new IDBFactory();
});

describe('offline outbox', () => {
  it('keeps entries in order and reports each sync outcome separately', async () => {
    let changes = 0;
    const stop = subscribe(() => changes++);
    await enqueue({ key: 'k1', summary: 'Bed 3 FHR 140', body });
    await enqueue({ key: 'k2', summary: 'Bed 3 FHR 999', body });
    await enqueue({ key: 'k3', summary: 'Bed 2 pulse', body });
    expect((await list()).map((i) => i.status)).toEqual(['queued', 'queued', 'queued']);

    const sent: string[] = [];
    await flush(async (events) => {
      sent.push(...events.map((e) => `${e.key}:${e.operation}`));
      return [
        { key: 'k1', status: 'acknowledged' },
        { key: 'k2', status: 'rejected', error: { code: 'INVALID_NUMBER', message: 'Out of range' } },
        { key: 'k3', status: 'conflict', error: { code: 'STALE_ASSIGNMENT', message: 'Bed changed' } },
      ];
    });
    expect(sent).toEqual(['k1:offline-record', 'k2:offline-record', 'k3:offline-record']);
    const items = await list();
    expect(items.map((i) => [i.key, i.status, i.error])).toEqual([
      ['k1', 'synced', undefined],
      ['k2', 'failed', 'Out of range'],
      ['k3', 'conflicted', 'Bed changed'],
    ]);
    expect(changes).toBeGreaterThanOrEqual(4);
    stop();
  });

  it('leaves items queued when the network fails, and only resends queued ones', async () => {
    await enqueue({ key: 'k1', summary: 's', body });
    await expect(flush(async () => Promise.reject(new Error('offline')))).rejects.toThrow('offline');
    expect((await list())[0]?.status).toBe('queued');
    await flush(async () => [{ key: 'k1', status: 'acknowledged' }]);
    let calls = 0;
    expect(await flush(async () => { calls++; return []; })).toBe(0);
    expect(calls).toBe(0);
    await remove('k1');
    expect(await list()).toEqual([]);
  });
});
