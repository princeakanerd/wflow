import AxeBuilder from '@axe-core/playwright';
import { expect, type APIRequestContext, type Page } from '@playwright/test';
import { randomUUID } from 'node:crypto';

/** Back up and reset the demonstration ward (fresh fixtures, 10:40 IST). */
export async function resetWard(request: APIRequestContext): Promise<void> {
  const res = await request.post('/api/v1/demo/reset', {
    data: { confirm: 'RESET' },
    headers: { 'Idempotency-Key': randomUUID() },
  });
  expect(res.ok(), await res.text()).toBeTruthy();
}

export async function advance(request: APIRequestContext, minutes: number): Promise<void> {
  const res = await request.post('/api/v1/demo/advance', { data: { minutes }, headers: { 'Idempotency-Key': randomUUID() } });
  expect(res.ok(), await res.text()).toBeTruthy();
}

/** Fail the test on any uncaught page error or console error. */
export function watchConsole(page: Page): string[] {
  const errors: string[] = [];
  page.on('pageerror', (e) => errors.push(`pageerror: ${e.message}`));
  page.on('console', (m) => {
    if (m.type() === 'error') errors.push(`console: ${m.text()}`);
  });
  return errors;
}

/** No serious or critical WCAG 2.1 AA violations. */
export async function expectAccessible(page: Page, exclude: string[] = []): Promise<void> {
  let builder = new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']);
  for (const sel of exclude) builder = builder.exclude(sel);
  const result = await builder.analyze();
  const serious = result.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
  expect(serious.map((v) => `${v.id}: ${v.help} (${v.nodes.slice(0, 3).map((n) => n.target.join(' ')).join(' | ')})`)).toEqual([]);
}
