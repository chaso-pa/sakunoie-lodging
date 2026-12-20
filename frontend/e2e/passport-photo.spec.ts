import { type APIRequestContext, expect, test } from '@playwright/test';
import { newApiContext } from './fixtures/api-context';
import { unexpectedErrors, watchPage } from './fixtures/page-watch';
import { defaultGuests, type SeededRegistration, seedRegistration } from './fixtures/seed';
import { uniqueRef } from './fixtures/synthetic';

/**
 * Passport photo upload (CLAUDE.md §13). The browser sends the photo to the API only; the API relays it to
 * the internal storage service, played here by e2e/fake-image-gateway.mjs on 127.0.0.1:8190 (started by
 * scripts/e2e-stack.sh). The fake verifies the API's ticket and signs receipts with the per-run key the API
 * trusts, so ticket, relay and receipt verification are real.
 */

const GATEWAY = 'http://127.0.0.1:8190';
const UPLOAD_PATH = /\/api\/v1\/guest-registrations\/manage\/guests\/[^/]+\/passport-images$/;

type RelayedUpload = {
  ticketValid: boolean;
  iss: string;
  path: string;
  origin: string | null;
  referer: string | null;
  bytes: number;
};

// Starts like a JPEG (the API checks magic bytes); a marker selects the fake gateway's answer.
const photo = (marker = '') =>
  Buffer.concat([Buffer.from([0xff, 0xd8, 0xff, 0xe0]), Buffer.from(marker, 'latin1'), Buffer.alloc(2048, 7)]);

const relayed = async (request: APIRequestContext): Promise<RelayedUpload[]> =>
  (await request.get(`${GATEWAY}/__e2e/uploads`)).json();

let seeded: SeededRegistration;

test.describe.configure({ mode: 'serial' });

test.beforeAll(async ({ playwright }) => {
  const api = await newApiContext(playwright);
  // The representative has no Japanese address, so a photo can be sent for them.
  seeded = await seedRegistration(api, {
    bookingReference: uniqueRef('photo'),
    plannedGuestCount: 1,
    guests: defaultGuests().slice(0, 1)
  });
  await api.dispose();
});

test('a guest without a Japanese address sends a passport photo; only the API is ever contacted', async ({
  page,
  context,
  request
}) => {
  const watch = await watchPage(context, page);
  const before = (await relayed(request)).length;

  await page.goto(`/en/registration/manage#token=${encodeURIComponent(seeded.editToken)}`);
  const section = page.getByRole('region', { name: 'Passport photo (optional)', exact: true });
  await expect(section).toBeVisible();
  await expect(section.getByText('No photo sent yet.')).toBeVisible();

  // A HEIC file is refused before anything is sent.
  await section.locator('input[type=file]').setInputFiles({ name: 'p.heic', mimeType: 'image/heic', buffer: photo() });
  await expect(section.getByText('Please choose a JPEG, PNG or WebP image.')).toBeVisible();

  await section
    .locator('input[type=file]')
    .setInputFiles({ name: 'IMG_0001 Test Rep.jpg', mimeType: 'image/jpeg', buffer: photo() });
  const uploadResponse = page.waitForResponse((r) => UPLOAD_PATH.test(new URL(r.url()).pathname));
  await section.getByRole('button', { name: 'Send', exact: true }).click();
  const response = await uploadResponse;
  expect(response.status()).toBe(200);
  await expect(section.getByText('Your photo has been sent.')).toBeVisible();
  await expect(section.getByText('1 photo sent')).toBeVisible();

  // The upload went to the API with the edit token in the header and the photo itself as the body
  // (not a form, so the file name is not sent; the body is checked by the unit and Go HTTP tests).
  const sentHeaders = await response.request().allHeaders();
  expect(sentHeaders.authorization).toBe(`Bearer ${seeded.editToken}`);
  expect(sentHeaders['content-type']).toBe('image/jpeg');

  // The browser never contacted the storage service, and nothing the API answered points at it.
  for (const url of watch.requestUrls) {
    expect(url).not.toContain(':8190');
    expect(url).not.toContain(seeded.editToken);
  }
  const answer = (await response.text()).toLowerCase();
  for (const leak of ['8190', 'gateway', 'ticket', 'receipt', '.jpg']) expect(answer).not.toContain(leak);

  // The API relayed it server-side with a valid ticket for this registration's folder.
  const uploads = await relayed(request);
  expect(uploads).toHaveLength(before + 1);
  const relay = uploads[uploads.length - 1];
  expect(relay.ticketValid).toBe(true);
  expect(relay.iss).toBe('sakunoie');
  expect(relay.origin).toBeNull();
  expect(relay.referer).toBeNull();
  expect(relay.path).toMatch(new RegExp(`^saku-no-ie/\\d{8}_${seeded.publicId}/Test_Rep_[0-9a-f]{8}_1\\.jpg$`));

  expect(watch.cspViolations).toEqual([]);
  expect(unexpectedErrors(watch.consoleErrors)).toEqual([]);
});

test('storage answers are mapped to guest messages and record nothing', async ({ page, context }) => {
  const watch = await watchPage(context, page);
  await page.goto(`/en/registration/manage#token=${encodeURIComponent(seeded.editToken)}`);
  const section = page.getByRole('region', { name: 'Passport photo (optional)', exact: true });
  await expect(section.getByText('1 photo sent')).toBeVisible();

  const cases: [string, number, string][] = [
    ['E2E-UNREADABLE', 422, 'The image could not be read.'],
    ['E2E-DOWN', 503, 'Photos cannot be stored right now.'],
    ['E2E-FORGE', 503, 'Photos cannot be stored right now.']
  ];
  for (const [marker, status, message] of cases) {
    await section
      .locator('input[type=file]')
      .setInputFiles({ name: 'p.jpg', mimeType: 'image/jpeg', buffer: photo(marker) });
    const uploadResponse = page.waitForResponse((r) => UPLOAD_PATH.test(new URL(r.url()).pathname));
    await section.getByRole('button', { name: 'Send', exact: true }).click();
    const response = await uploadResponse;
    expect(response.status(), marker).toBe(status);
    expect((await response.text()).toLowerCase(), marker).not.toContain('gateway');
    await expect(section.getByText(message, { exact: false })).toBeVisible();
    await expect(section.getByText('1 photo sent')).toBeVisible();
  }
  expect(watch.cspViolations).toEqual([]);
});
