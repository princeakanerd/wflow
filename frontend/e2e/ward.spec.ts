import { readFileSync } from 'node:fs';
import { expect, spoken, test, type Page } from './fixtures';
import { advance, expectAccessible, resetWard, watchConsole } from './helpers';

const readLocale = (locale: string) =>
  JSON.parse(readFileSync(new URL(`../src/i18n/locales/${locale}.json`, import.meta.url), 'utf8')) as Record<string, string>;

test.beforeEach(async ({ request, page }) => {
  await resetWard(request);
  // Work in English so assertions read naturally; Hindi is covered below.
  await page.addInitScript(() => localStorage.setItem('pehli.language', 'en-IN'));
});

async function command(page: Page, text: string) {
  await page.getByLabel('Type a command').fill(text);
  await page.getByRole('button', { name: 'Send' }).click();
}

test('the ward board shows every bed and its state', async ({ page }) => {
  const errors = watchConsole(page);
  await page.goto('/app');
  for (const name of ['Sunita', 'Rukhsana', 'Meena', 'Pooja']) {
    await expect(page.getByRole('button', { name: new RegExp(name) })).toBeVisible();
  }
  // Each card shows who she is and, only when needed, the emergency; her
  // readings are behind the card, on the bed page.
  const pooja = page.getByRole('button', { name: /Bed 4.*1 alert.*Pooja/ });
  await expect(pooja).toBeVisible();
  await expect(pooja).not.toContainText(/bpm/);
  await expect(page.getByRole('button', { name: /Bed 3.*Meena/ })).not.toContainText(/alert/);
  await expect(page.getByText('Empty', { exact: true })).toHaveCount(2);
  await expect(page.getByText('Synthetic data', { exact: true })).toBeVisible();
  await pooja.click();
  await expect(page.getByRole('heading', { name: 'Pooja' })).toBeVisible();
  await expect(page.getByText(/138 bpm/).first()).toBeVisible();
  expect(errors).toEqual([]);
});

test('a spoken reading is read back, confirmed and charted', async ({ page }) => {
  await page.goto('/app');
  await command(page, 'Bed teen, dhadkan ek sau chalis');
  const card = page.getByRole('alertdialog', { name: 'Confirm the read-back' });
  await expect(card).toContainText('Bed 3, Meena');
  await expect(card).toContainText('140');
  const save = card.getByRole('button', { name: /Haan/ });
  await expect(save).toBeEnabled(); // armed after the read-back
  // The read-back was spoken (silently, through the test recorder).
  expect((await spoken(page)).some((s) => s.text.includes('140'))).toBe(true);
  await save.click();
  await expect(page.getByText('Saved and time-stamped.')).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Meena' })).toBeVisible();
  await expect(page.getByText('140 bpm').first()).toBeVisible();
  // The chart and its table view agree.
  await page.getByRole('tab', { name: 'Table' }).click();
  await expect(page.getByRole('table')).toContainText('140 bpm');
  await page.getByRole('button', { name: 'Back to beds' }).click();
  await expect(page.getByRole('button', { name: /Bed 3.*Meena/ })).toBeVisible();
});

test('"Yes, confirm." said after the read-back saves it', async ({ page }) => {
  await page.goto('/app');
  await command(page, 'Bed teen, dhadkan ek sau chalis');
  const card = page.getByRole('alertdialog', { name: 'Confirm the read-back' });
  await expect(card.getByRole('button', { name: /Haan/ })).toBeEnabled();
  await command(page, 'Yes, confirm.');
  await expect(page.getByText('Saved and time-stamped.')).toBeVisible();
});

test('"nahi" cancels without saving', async ({ page }) => {
  await page.goto('/app');
  await command(page, 'Bed do, dhadkan ek sau tees');
  await expect(page.getByRole('alertdialog')).toBeVisible();
  await page.getByRole('button', { name: /Nahi/ }).click();
  await expect(page.getByText('Cancelled. Nothing was saved.')).toBeVisible();
  await expect(page.getByText('132 bpm').first()).toBeVisible();
});

test('questions are answered from the chart, and a reading without a bed asks which bed', async ({ page }) => {
  await page.goto('/app');
  await command(page, 'Kiski dhadkan baaki hai?');
  await expect(page.getByText('Answer from the chart')).toBeVisible();
  await expect(page.getByText(/Bed 2: FHR overdue/)).toBeVisible();

  await command(page, 'dhadkan ek sau chalis');
  await expect(page.getByText('Which bed? Say or tap the bed number first.')).toBeVisible();
  // Tapping the bed sends the reading with it: straight to the read-back.
  await page.getByRole('button', { name: 'Bed 3', exact: true }).click();
  const card = page.getByRole('alertdialog', { name: 'Confirm the read-back' });
  await expect(card).toContainText('Bed 3, Meena');
  await expect(card).toContainText('140');
  await card.getByRole('button', { name: /Nahi/ }).click();
});

test('the Sentinel, alerts and their actions work on a stalled labour', async ({ page, request }) => {
  await page.goto('/app/bed/4');
  await expect(page.getByRole('heading', { name: 'Pooja' })).toBeVisible();
  await expect(page.getByText('Referral packet ready if the doctor decides to refer')).toBeVisible();
  const alerts = page.getByRole('region', { name: 'Review alerts' });
  await expect(alerts).toContainText('Cervical progress review');
  await alerts.getByRole('button', { name: 'Acknowledge' }).click();
  await expect(alerts).toContainText('acknowledged');
  await alerts.getByRole('button', { name: 'Doctor informed' }).click();
  await expect(alerts).toContainText('action documented');

  // Advancing the clock starts a countdown on Meena (7 cm, threshold 3 h).
  await page.getByRole('button', { name: /ward clock and demo controls/ }).click();
  await page.getByRole('button', { name: '+1 hour' }).click();
  await expect(page.getByRole('button', { name: /11:40.*ward clock/ })).toBeVisible();
  await page.keyboard.press('Escape');
  // 7 cm was first documented 70 min before 10:40; the countdown starts at 135 min.
  await advance(request, 5);
  await page.getByRole('button', { name: 'Back to beds' }).click();
  await page.getByRole('button', { name: /Bed 3.*Meena/ }).click();
  await expect(page.getByText('Cervix 7 cm for 2 h 15 min; review threshold in 45 min')).toBeVisible();
});

test('quick entry saves with large controls and asks for a recheck of exceptional values', async ({ page }) => {
  await page.goto('/app');
  await page.getByRole('button', { name: /Quick entry/ }).click();
  const dialog = page.getByRole('dialog', { name: 'Quick entry' });
  await dialog.getByRole('button', { name: /Bed 1/ }).click();
  await dialog.getByRole('button', { name: 'Maternal pulse' }).click();
  await dialog.getByRole('button', { name: '8', exact: true }).click();
  await dialog.getByRole('button', { name: '8', exact: true }).click();
  await dialog.getByRole('button', { name: 'Confirm and save' }).click();
  await expect(dialog.getByText(/Bed 1 · Maternal pulse 88 · saved/)).toBeVisible();

  await dialog.getByRole('button', { name: 'Fetal heart rate' }).click();
  for (const k of ['2', '4', '0']) await dialog.getByRole('button', { name: k, exact: true }).click();
  await dialog.getByRole('button', { name: 'Confirm and save' }).click();
  await expect(dialog.getByText(/outside the expected range/)).toBeVisible();
  await dialog.getByLabel(/rechecked this unusual value/).check();
  await dialog.getByRole('button', { name: 'Confirm and save' }).click();
  await expect(dialog.getByText(/Fetal heart rate 240 · saved/)).toBeVisible();
});

test('commands work in Tamil, and Hinglish still works with Tamil selected', async ({ page }) => {
  const ta = readLocale('ta-IN');
  await page.goto('/app');
  await page.locator('#nurse-language').selectOption('ta-IN');
  const dock = page.getByRole('region', { name: ta['voice.title']! });
  await expect(dock.getByText(ta['voice.tapToSpeak']!)).toBeVisible();

  // Type a Tamil command ("bed 3, heartbeat one hundred and forty").
  await page.locator('#command').fill('படுக்கை 3, இதயத் துடிப்பு நூற்று நாற்பது');
  await dock.getByRole('button', { name: ta['common.send']! }).click();
  const card = page.getByRole('alertdialog', { name: ta['voice.confirmReadbackAria']! });
  await expect(card).toContainText('140');
  await card.getByRole('button', { name: ta['bed.haanSave']! }).click();
  await expect(page.getByText(ta['voice.savedTimestamped']!)).toBeVisible();

  await page.locator('#command').fill('Bed do, dhadkan ek sau tees');
  await dock.getByRole('button', { name: ta['common.send']! }).click();
  await expect(page.getByRole('alertdialog', { name: ta['voice.confirmReadbackAria']! })).toContainText('Rukhsana');
});

test('an exceptional spoken value needs a bedside recheck before it saves', async ({ page }) => {
  await page.goto('/app');
  await command(page, 'Bed 3, FHR 40');
  const card = page.getByRole('alertdialog', { name: 'Confirm the read-back' });
  await expect(card).toContainText('40');
  const recheck = card.getByRole('checkbox', { name: /rechecked it at the bedside/ });
  const save = card.getByRole('button', { name: /Haan/ });
  await expect(recheck).toBeVisible();
  await expect(save).toBeDisabled();
  await recheck.check();
  await expect(save).toBeEnabled();
  await save.click();
  await expect(page.getByText('Saved and time-stamped.')).toBeVisible();
  await expect(page.getByText('40 bpm').first()).toBeVisible();
});

test('typed handover opens the handover, and a phrasebook line is offered for the mother', async ({ page }) => {
  await page.goto('/app');
  await command(page, 'Please drink some water.');
  await expect(page.getByText('Phrase for the mother')).toBeVisible();
  await expect(page.getByText('That is not on the chart')).toBeHidden();
  await command(page, 'handover');
  await expect(page).toHaveURL(/\/app\/handover$/);
});

test('the nurse language changes what is spoken and shown', async ({ page }) => {
  await page.goto('/app/bed/4');
  await page.getByLabel('Nurse language').selectOption('hi-IN');
  await expect(page.getByText('डॉक्टर रेफ़र करने का निर्णय लें तो रेफ़रल पैकेट तैयार है')).toBeVisible();
});

test('the ward app meets WCAG 2.1 AA (no serious or critical issues)', async ({ page }) => {
  await page.goto('/app/bed/3');
  await expect(page.getByRole('heading', { name: 'Meena' })).toBeVisible();
  await expectAccessible(page);
});

test('the ward app meets WCAG 2.1 AA in another language too, Sentinel cards included', async ({ page }) => {
  const hi = readLocale('hi-IN');
  await page.addInitScript(() => localStorage.setItem('pehli.language', 'hi-IN'));
  await page.goto('/app');
  await expect(page.getByRole('region', { name: hi['ward.spokenAlertsAria']! }).getByRole('listitem').first()).toBeVisible();
  await expectAccessible(page);
  await page.goto('/app/bed/4');
  await expect(page.getByRole('region', { name: hi['bed.sentinelAria']! })).toBeVisible();
  await expectAccessible(page);
});

test('a remark about a mother is answered, flagged when urgent, and saved as a note on tap', async ({ page }) => {
  await page.goto('/app/bed/3');
  await expect(page.getByRole('heading', { name: 'Meena' })).toBeVisible();
  const encounterId = await page.evaluate(async () => {
    const r = await fetch('/api/v1/ward');
    const w = (await r.json()) as { beds: { bed: number; encounter?: { id: string } }[] };
    return w.beds.find((b) => b.bed === 3)!.encounter!.id;
  });
  // The local model is not part of this run: stand in for its reply.
  await page.route('**/api/v1/voice/interpret', (route) =>
    route.fulfill({ json: { intent: 'assistant', kind: 'note', urgent: true, bed: 3, name: 'Meena', encounterId,
      said: 'Meena is on emergency', language: 'en-IN', reply: 'Meena in bed 3 is on emergency. Call the doctor now.' } }));
  await command(page, 'Meena is on emergency');
  await expect(page.getByText('Urgent: call the doctor')).toBeVisible();
  await expect(page.getByText('Meena in bed 3 is on emergency. Call the doctor now.')).toBeVisible();
  await expect(page.getByText('That is not on the chart')).toBeHidden();
  expect((await spoken(page)).some((s) => s.text.includes('Call the doctor'))).toBe(true);
  await page.getByRole('button', { name: 'Save note for Meena (bed 3)' }).click();
  await expect(page.getByText("Note saved to Meena's chart.")).toBeVisible();
  const notes = page.getByRole('region', { name: 'Notes' });
  await expect(notes).toContainText('Meena is on emergency');
});
