import { expect, test } from '@playwright/test';

// Captures screenshots for design review (not assertions on pixels).
const SHOTS = process.env.SHOTS_DIR ?? 'test-results/shots';

test.describe('visual review', () => {
  test.skip(!process.env.VISUAL, 'set VISUAL=1 to capture review screenshots');

  test('site', async ({ page }) => {
    await page.goto('/');
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
    await page.waitForTimeout(800);
    await page.screenshot({ path: `${SHOTS}/site-hero.png` });
    for (const id of ['problem', 'how', 'sentinel', 'follow-up', 'interop', 'safety', 'architecture', 'faq']) {
      await page.locator(`#${id}`).scrollIntoViewIfNeeded();
      await page.waitForTimeout(500);
      await page.screenshot({ path: `${SHOTS}/site-${id}.png` });
    }
    await page.screenshot({ path: `${SHOTS}/site-full.png`, fullPage: true });
  });

  test('app', async ({ page }) => {
    await page.goto('/app/bed/4');
    await expect(page.getByRole('heading', { name: 'Pooja' })).toBeVisible();
    await page.waitForTimeout(1200);
    await page.screenshot({ path: `${SHOTS}/app-ward.png` });
    await page.screenshot({ path: `${SHOTS}/app-ward-full.png`, fullPage: true });
    await page.goto('/app/follow-up');
    await page.waitForTimeout(800);
    await page.screenshot({ path: `${SHOTS}/app-followup.png` });
    await page.goto('/app/handover');
    await page.waitForTimeout(800);
    await page.screenshot({ path: `${SHOTS}/app-handover.png` });
    await page.emulateMedia({ colorScheme: 'dark' });
    await page.evaluate(() => localStorage.setItem('pehli.night', 'true'));
    await page.goto('/app/bed/3');
    await page.waitForTimeout(1000);
    await page.screenshot({ path: `${SHOTS}/app-night.png` });
    await page.evaluate(() => localStorage.setItem('pehli.night', 'false'));
  });

  test('phone', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto('/');
    await page.waitForTimeout(800);
    await page.screenshot({ path: `${SHOTS}/phone-site.png` });
    await page.goto('/app');
    await page.waitForTimeout(1200);
    await page.screenshot({ path: `${SHOTS}/phone-app.png`, fullPage: true });
  });
});
