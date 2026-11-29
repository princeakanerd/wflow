import { readFileSync } from 'node:fs';
import { expect, test } from './fixtures';
import { expectAccessible, resetWard, watchConsole } from './helpers';

const readLocale = (locale: string) =>
  JSON.parse(readFileSync(new URL(`../src/i18n/locales/${locale}.json`, import.meta.url), 'utf8')) as Record<string, string>;

// Wispr Flow types into whichever box has focus: a whole phrase at once, or
// synthetic keystrokes far faster than a hand. insertText reproduces the
// first, pressSequentially with no delay the second.

test.beforeEach(async ({ request, page }) => {
  await resetWard(request);
  await page.addInitScript(() => {
    localStorage.setItem('pehli.language', 'en-IN');
    localStorage.setItem('pehli.flow', 'true');
  });
});

test('a sentence dictated with Wispr Flow is sent by itself, verified and saved by dictation', async ({ page }) => {
  const errors = watchConsole(page);
  await page.goto('/app');
  await expect(page.getByRole('button', { name: 'Dictate with Wispr Flow' })).toHaveAttribute('aria-pressed', 'true');
  await expect(page.getByText('Wispr Flow dictation is on.')).toBeVisible();
  await expectAccessible(page);

  const box = page.getByLabel('Dictate with Wispr Flow or type a command');
  await box.focus();
  await page.keyboard.insertText('Bed 3: the FHR is 140 bpm.');
  // No Send click: it goes once Flow stops typing.
  const card = page.getByRole('alertdialog', { name: 'Confirm the read-back' });
  await expect(card).toContainText('Bed 3, Meena');
  await expect(card).toContainText('Dictated with Wispr Flow');
  await expect(card).toContainText(/easily confused with/);
  await expect(card.getByRole('button', { name: /Haan/ })).toBeEnabled();
  await expectAccessible(page);

  // The box keeps focus, so the confirmation is dictated too.
  await expect(box).toBeFocused();
  await page.keyboard.insertText('Yes, that’s correct.');
  await expect(page.getByText('Saved and time-stamped.')).toBeVisible();
  await expect(page.getByRole('button', { name: /Bed 3.*Meena/ })).toContainText('140');
  expect(errors).toEqual([]);
});

test('Hindi and Hinglish from Flow, fast synthetic typing, and a hand edit that stops the auto-send', async ({ page }) => {
  await page.goto('/app');
  const box = page.getByLabel('Dictate with Wispr Flow or type a command');
  await box.focus();
  await box.pressSequentially('बेड 2 की धड़कन 132 है।', { delay: 0 });
  const card = page.getByRole('alertdialog', { name: 'Confirm the read-back' });
  await expect(card).toContainText('132');
  await card.getByRole('button', { name: /Nahi/ }).click();
  await expect(page.getByText('Cancelled. Nothing was saved.')).toBeVisible();

  await box.focus();
  await page.keyboard.insertText('Bed 1 ka pulse 88');
  await expect(page.getByText('Flow typed this. Sending…')).toBeVisible();
  await page.keyboard.press('Backspace'); // the nurse corrects 88 to 86: nothing is sent behind her back
  await expect(page.getByText('Flow typed this. Sending…')).toBeHidden();
  await page.waitForTimeout(1500);
  await expect(page.getByRole('alertdialog')).toBeHidden();
  await page.keyboard.type('6');
  await page.keyboard.press('Enter');
  await expect(card).toContainText('86');
  await expect(card).toContainText('Dictated with Wispr Flow');
});

test('typing by hand in Flow mode is still typed text', async ({ page }) => {
  await page.goto('/app');
  const box = page.getByLabel('Dictate with Wispr Flow or type a command');
  await box.pressSequentially('Bed 4, pulse 92', { delay: 80 });
  await page.waitForTimeout(1200);
  await expect(page.getByRole('alertdialog')).toBeHidden(); // nothing sent on its own
  await page.keyboard.press('Enter');
  const card = page.getByRole('alertdialog', { name: 'Confirm the read-back' });
  await expect(card).toContainText('92');
  await expect(card).not.toContainText('Dictated');
});

test('Nepali and Sindhi, added from Flow’s language list, chart by dictation', async ({ page }) => {
  const ne = readLocale('ne-IN');
  const sd = readLocale('sd-IN');
  await page.goto('/app');
  const box = page.locator('#command');
  const card = page.getByRole('alertdialog');

  await page.locator('#nurse-language').selectOption('ne-IN');
  await expect(page.getByText(/नेपाली:.*✓/)).toBeVisible();
  await box.focus();
  // "छ" is both six and "is": here it is "is".
  await page.keyboard.insertText('बेड ३ को धड्कन १४० छ।');
  await expect(card).toContainText('140');
  await expect(card).toContainText('मुटुको धड्कन'); // the read-back is in Nepali
  await card.getByRole('button', { name: ne['bed.nahi']! }).click();

  await page.locator('#nurse-language').selectOption('sd-IN');
  await expect(page.locator('html')).toHaveAttribute('dir', 'rtl');
  await expect(box).toHaveAttribute('dir', 'rtl');
  await page.getByRole('button', { name: sd['flow.showTips']! }).click();
  await expect(page.getByText('Flow → Settings → Languages', { exact: false })).toBeVisible();
  await box.focus();
  await page.keyboard.insertText('بيڊ 2، ڌڙڪڻ 136 آهي۔');
  await expect(card).toContainText('136');
  await expect(card).toContainText('ڌڙڪڻ');
  await expectAccessible(page);
});

test('Flow mode can be turned off and its tips name the right language setting', async ({ page }) => {
  await page.goto('/app');
  await page.getByRole('button', { name: 'Flow tips' }).click();
  await expect(page.getByText('Flow recognises English by itself.')).toBeVisible();
  await page.getByRole('button', { name: 'Dictate with Wispr Flow' }).click();
  await expect(page.getByText('Wispr Flow dictation is on.')).toBeHidden();
  await expect(page.getByLabel('Type a command', { exact: true })).toBeVisible();
});
