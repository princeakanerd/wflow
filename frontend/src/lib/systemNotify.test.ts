import { freshNotices, show } from './systemNotify';

describe('system notifications', () => {
  it('raises each alert once, and nothing already on screen at start', () => {
    const seen = new Set(['a1']);
    expect(freshNotices(seen, [{ id: 'a1', title: 'Bed 3', body: 'old' }])).toEqual([]);
    const next = freshNotices(seen, [{ id: 'a1', title: 'Bed 3', body: 'old' }, { id: 'a2', title: 'Bed 4', body: 'FHR 104' }]);
    expect(next.map((n) => n.id)).toEqual(['a2']);
    expect(freshNotices(seen, [{ id: 'a2', title: 'Bed 4', body: 'FHR 104' }])).toEqual([]);
  });

  it('shows nothing without permission and a persistent notification with it', async () => {
    const made: { title: string; options: NotificationOptions }[] = [];
    class FakeNotification {
      static permission: NotificationPermission = 'default';
      constructor(title: string, options: NotificationOptions) {
        made.push({ title, options });
      }
    }
    vi.stubGlobal('Notification', FakeNotification);
    await show([{ id: 'a2', title: 'Bed 4', body: 'FHR 104' }]);
    expect(made).toEqual([]);
    FakeNotification.permission = 'granted';
    await show([{ id: 'a2', title: 'Bed 4', body: 'FHR 104', lang: 'hi-IN' }]);
    expect(made).toHaveLength(1);
    expect(made[0]!.options).toMatchObject({ tag: 'a2', requireInteraction: true, lang: 'hi-IN' });
    vi.unstubAllGlobals();
  });
});
