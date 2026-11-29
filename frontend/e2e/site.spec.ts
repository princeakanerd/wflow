import { expect, test } from './fixtures';
import { expectAccessible, resetWard, watchConsole } from './helpers';
import { readFileSync } from 'node:fs';

const appVersion = (JSON.parse(readFileSync(new URL('../package.json', import.meta.url), 'utf8')) as { version: string }).version;

test.beforeEach(async ({ request }) => resetWard(request));

test('the product site introduces the product and leads into the ward', async ({ page }) => {
  const errors = watchConsole(page);
  await page.goto('/');
  await expect(page).toHaveTitle(/Pehli Saans/);
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(/The labour chart\s*that listens\./);

  // Every section the navigation promises exists.
  for (const id of ['how', 'sentinel', 'follow-up', 'interop', 'safety', 'architecture', 'pilot', 'faq']) {
    await expect(page.locator(`#${id}`)).toHaveCount(1);
  }
  await expect(page.getByRole('heading', { name: 'Five moments, no hands.' })).toBeVisible();
  await expect(page.getByText('See the threshold before you cross it.')).toBeVisible();

  // Statistics link to their primary sources.
  for (const [source, href] of [
    ['Chaturvedi et al., BMJ Open, 2015', 'https://doi.org/10.1136/bmjopen-2014-006211'],
    ['NFHS-6 (2023-24), MoHFW, 2026', 'https://www.pib.gov.in/PressReleasePage.aspx?PRID=2266600'],
    ['UN IGME, Standing Up for Stillbirth, 2024', 'https://data.unicef.org/resources/standing-up-for-stillbirth-report/'],
    ['Sanghvi et al., Glob Health Sci Pract, 2019', 'https://doi.org/10.9745/GHSP-D-19-00195'],
  ]) {
    await expect(page.getByRole('link', { name: source })).toHaveAttribute('href', href);
  }

  // The FAQ answers open and close.
  const q = page.getByText('What if it mishears 104 as 140?');
  await q.click();
  await expect(page.locator('#faq').getByText(/spelled out digit by digit/)).toBeVisible();

  await page.getByRole('link', { name: 'Step into the ward' }).click();
  await expect(page).toHaveURL(/\/app$/);
  await expect(page.getByRole('button', { name: /Bed 1.*Sunita/ })).toBeVisible();
  expect(errors).toEqual([]);
});

test('the site meets WCAG 2.1 AA (no serious or critical issues)', async ({ page }) => {
  await page.goto('/');
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  await expectAccessible(page);
});

test('unknown pages explain themselves and offer a way back', async ({ page }) => {
  await page.goto('/no-such-page');
  await expect(page.getByRole('heading', { name: 'This page is not on the chart.' })).toBeVisible();
  await page.getByRole('link', { name: 'Home' }).click();
  await expect(page).toHaveURL(/\/$/);
});

test('the API contract and health are served beside the app', async ({ request }) => {
  const health = await request.get('/health');
  // The server and the web app are released together, so their versions match.
  expect((await health.json()).version).toBe(appVersion);
  const spec = await request.get('/openapi.json');
  expect((await spec.json()).paths['/api/v1/insights']).toBeTruthy();
});
