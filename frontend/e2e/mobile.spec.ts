import { expect, test, type Page } from '@playwright/test';
import { resetWard } from './helpers';

// UI-001: at 390 px, no page-level horizontal overflow, and the voice
// controls stay reachable.
async function noHorizontalOverflow(page: Page) {
  // Compare with the device width: a mobile browser widens innerWidth to fit
  // overflowing content, which would hide the very bug being checked.
  const width = await page.evaluate(() => document.documentElement.scrollWidth);
  expect(width).toBeLessThanOrEqual(page.viewportSize()!.width);
}

test.beforeEach(async ({ request }) => resetWard(request));

test('the site works on a phone', async ({ page }) => {
  await page.goto('/');
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  await noHorizontalOverflow(page);
  await page.getByRole('button', { name: 'Open menu' }).click();
  await page.getByRole('dialog', { name: 'Menu' }).getByRole('link', { name: 'Safety' }).click();
  await expect(page.locator('#safety')).toBeInViewport();
});

test('the ward app works at 390 px', async ({ page }) => {
  await page.goto('/app');
  await expect(page.getByRole('button', { name: /Bed 1.*Sunita/ })).toBeVisible();
  await noHorizontalOverflow(page);
  await expect(page.getByLabel('Type a command')).toBeAttached();
  await page.getByRole('navigation', { name: 'Ward app' }).last().getByRole('link', { name: 'Follow-up' }).click();
  await expect(page.getByRole('heading', { name: 'Postpartum follow-up' })).toBeVisible();
  await noHorizontalOverflow(page);
});

test('Wispr Flow mode works on a phone, in a right-to-left language too', async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('pehli.flow', 'true');
    localStorage.setItem('pehli.language', 'sd-IN');
  });
  await page.goto('/app');
  const box = page.getByLabel('Dictate with Wispr Flow or type a command');
  await box.scrollIntoViewIfNeeded();
  await page.getByRole('button', { name: 'Flow tips' }).click();
  await noHorizontalOverflow(page);
  await box.focus();
  await page.keyboard.insertText('بيڊ 3، ڌڙڪڻ 140');
  const card = page.getByRole('alertdialog', { name: 'Confirm the read-back' });
  await expect(card).toContainText('140');
  await expect(card.getByRole('button', { name: /Haan/ })).toBeInViewport({ ratio: 0.5 });
  await noHorizontalOverflow(page);
});
