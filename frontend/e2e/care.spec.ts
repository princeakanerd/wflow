import { expect, test } from './fixtures';
import { readFile } from 'node:fs/promises';
import { advance, resetWard, watchConsole } from './helpers';

test.beforeEach(async ({ request, page }) => {
  await resetWard(request);
  await page.addInitScript(() => localStorage.setItem('pehli.language', 'en-IN'));
});

test('birth → consent → WhatsApp-style check-in → danger sign → ASHA task', async ({ page, request }) => {
  const errors = watchConsole(page);
  await page.goto('/app/bed/1');
  await expect(page.getByRole('heading', { name: 'Sunita' })).toBeVisible();

  // Record the birth through read-back and confirmation.
  await page.getByRole('button', { name: 'Record birth' }).click();
  const birth = page.getByRole('dialog', { name: 'Record birth' });
  await birth.getByRole('button', { name: 'Girl' }).click();
  await birth.getByRole('button', { name: 'Read back' }).click();
  await birth.getByRole('button', { name: /Haan/ }).click();
  await expect(birth.getByText('Saved for bed 1, Sunita.')).toBeVisible();
  await birth.getByRole('button', { name: 'Done' }).click();

  // Enrol with consent.
  await page.getByRole('button', { name: 'Enrol' }).click();
  const enrol = page.getByRole('dialog', { name: 'Postpartum follow-up' });
  await enrol.getByLabel("Mother's mobile").fill('98765 43210');
  await enrol.getByLabel('Her language').selectOption('hi-IN');
  await enrol.getByLabel('ASHA name').fill('Kamla');
  await enrol.getByLabel("ASHA's mobile").fill('91234 56789');
  await enrol.getByLabel("ASHA's language").selectOption('ta-IN');
  await expect(enrol.getByRole('button', { name: 'Enrol' })).toBeDisabled(); // consent first
  await enrol.getByRole('checkbox').check();
  await enrol.getByRole('button', { name: 'Enrol' }).click();
  await expect(enrol.getByText('Sunita is enrolled.')).toBeVisible();
  await enrol.getByRole('link', { name: 'Open the follow-up console' }).click();

  // 24 hours later the opening template goes out in Hindi.
  await expect(page.getByRole('heading', { name: 'Postpartum follow-up' })).toBeVisible();
  await page.getByRole('button', { name: /Sunita.*Open check-in/ }).click();
  await advance(request, 24 * 60);
  const phone = page.getByRole('region', { name: 'Conversation with Sunita' });
  await expect(phone.getByText(/नमस्ते Sunita/)).toBeVisible({ timeout: 15_000 });

  // She taps हाँ for heavy bleeding.
  await phone.getByRole('button', { name: 'हाँ' }).click();
  await expect(phone.getByText(/एम्बुलेंस के लिए 108/)).toBeVisible();
  // The nurse reads it in her language underneath.
  await expect(phone.getByText(/Please come to the hospital now or call 108/)).toBeVisible();
  const tasks = page.getByRole('region', { name: 'ASHA tasks' });
  await expect(tasks.getByText('Urgent')).toBeVisible();
  await expect(tasks).toContainText('Heavy bleeding');
  await expect(page.getByRole('region', { name: 'Why Sunita needs attention' })).toContainText('Heavy bleeding');
  // Her ASHA is messaged in Tamil, apart from the mother's conversation.
  await expect(tasks.getByText('View message sent to ASHA')).toBeVisible({ timeout: 15_000 });
  await tasks.getByText('View message sent to ASHA').click();
  await expect(tasks.getByText(/அதிக இரத்தப்போக்கு/)).toBeVisible();
  await expect(phone).not.toContainText('Kamla');
  await tasks.getByRole('button', { name: 'ASHA confirmed alert' }).click();
  await expect(tasks.getByText('ASHA on the way · 1')).toBeVisible();

  // The next question is asked as an interactive message (no template).
  await expect(phone.getByText(/क्या आपको बुखार/)).toBeVisible();
  expect(errors).toEqual([]);
});

test('ABHA linking, FHIR export and the referral packet', async ({ page }) => {
  await page.goto('/app/bed/3');
  await page.getByRole('tab', { name: 'Care continuity' }).click();
  const care = page.getByRole('region', { name: 'Care continuity' });
  await care.getByRole('button', { name: 'Link ABHA' }).click();
  const dialog = page.getByRole('dialog', { name: 'Link ABHA' });
  await dialog.getByLabel('ABHA number').fill('1234');
  await dialog.getByRole('button', { name: 'Link' }).click();
  await expect(dialog.getByRole('alert')).toContainText('14 digits');
  await dialog.getByLabel('ABHA number').fill('91 2345 6789 0123');
  await dialog.getByLabel('ABHA address').fill('Meena.Devi@abdm');
  await dialog.getByRole('button', { name: 'Link' }).click();
  await expect(care).toContainText('••-••••-••••-0123');
  await expect(page.getByText('ABHA linked')).toBeVisible();

  const download = page.waitForEvent('download');
  await care.getByRole('button', { name: 'Download', exact: true }).click();
  const file = await download;
  expect(file.suggestedFilename()).toMatch(/\.fhir\.json$/);
  const bundle = JSON.parse(await readFile(await file.path(), 'utf8'));
  expect(bundle.resourceType).toBe('Bundle');
  expect(bundle.type).toBe('document');
  expect(JSON.stringify(bundle)).toContain('https://healthid.ndhm.gov.in');

  // The same record profiled for ABDM exchange.
  const abdm = page.waitForEvent('download');
  await care.getByRole('button', { name: 'Download as an ABDM discharge summary' }).click();
  const summary = JSON.parse(await readFile(await (await abdm).path(), 'utf8'));
  expect(summary.meta.profile).toContain('https://nrces.in/ndhm/fhir/r4/StructureDefinition/DocumentBundle');
  expect(summary.entry[0].resource.type.coding[0].code).toBe('373942005');

  await care.getByRole('button', { name: 'Open' }).click();
  const referral = page.getByRole('dialog', { name: 'Referral packet' });
  await expect(referral.getByText('For the receiving team')).toBeVisible();
  await expect(referral.getByText(/not a recommendation/)).toBeVisible();
});

test('handover reads every bed in the chosen language and can be acknowledged', async ({ page }) => {
  await page.goto('/app/handover');
  await page.locator('#handover-language').selectOption('ta-IN');
  await expect(page.getByText(/படுக்கை|பெட்/).first()).toBeVisible();
  await page.locator('#handover-language').selectOption('en-IN');
  await expect(page.getByText(/^Bed 4, Pooja/)).toBeVisible();
  await page.getByPlaceholder('Outgoing nurse').fill('Asha');
  await page.getByPlaceholder('Incoming nurse').fill('Rani');
  await page.getByRole('button', { name: 'Acknowledge' }).click();
  await expect(page.getByText('Handover acknowledged.')).toBeVisible();
});

test('a mother without WhatsApp is called instead and answers with the keypad', async ({ page, request }) => {
  await page.goto('/app/bed/1');
  await page.getByRole('button', { name: 'Record birth' }).click();
  const birth = page.getByRole('dialog', { name: 'Record birth' });
  await birth.getByRole('button', { name: 'Boy' }).click();
  await birth.getByRole('button', { name: 'Read back' }).click();
  await birth.getByRole('button', { name: /Haan/ }).click();
  await birth.getByRole('button', { name: 'Done' }).click();

  await page.getByRole('button', { name: 'Enrol' }).click();
  const enrol = page.getByRole('dialog', { name: 'Postpartum follow-up' });
  await enrol.getByLabel("Mother's mobile").fill('98765 43210');
  await enrol.getByLabel('Contact by').selectOption('call');
  await enrol.getByLabel('Her language').selectOption('te-IN');
  await enrol.getByRole('checkbox').check();
  await enrol.getByRole('button', { name: 'Enrol' }).click();
  await enrol.getByRole('link', { name: 'Open the follow-up console' }).click();

  await page.getByRole('button', { name: /Sunita.*Open check-in/ }).click();
  await advance(request, 24 * 60);
  const phone = page.getByRole('region', { name: 'Conversation with Sunita' });
  await expect(phone.getByText(/voice call/)).toBeVisible();
  await expect(phone.getByText('Spoken').first()).toBeVisible({ timeout: 15_000 });
  await phone.getByRole('button', { name: /^Press 2:/ }).click();
  await expect(phone.getByText(/జ్వరం/).first()).toBeVisible({ timeout: 15_000 });
});
