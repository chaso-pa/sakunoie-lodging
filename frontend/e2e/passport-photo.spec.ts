import { createHash, createPrivateKey, generateKeyPairSync, type KeyObject, sign } from 'node:crypto';
import { existsSync, readFileSync } from 'node:fs';
import path from 'node:path';
import { expect, type Route, test } from '@playwright/test';
import { newApiContext, WEB_URL } from './fixtures/api-context';
import { unexpectedErrors, watchPage } from './fixtures/page-watch';
import { defaultGuests, type SeededRegistration, seedRegistration } from './fixtures/seed';
import { uniqueRef } from './fixtures/synthetic';

/**
 * Passport photo upload through image-post-gateway (docs/image-post-gateway.md §4.5). The gateway is a
 * separate project, so this spec plays it: `page.route` answers its origin and signs a real Ed25519
 * receipt with the per-run key that `scripts/e2e-stack.sh` generated and configured in the API. The API
 * ticket, the receipt verification, CORS to the API and the page CSP are all real.
 */

type GatewayKeys = { origin: string; receiptKid: string; receiptPrivate: string; receiptPublic: string };

const keysFile = path.join(process.env.E2E_STATE_DIR ?? path.join(__dirname, '..', '.e2e-stack'), 'image-gateway.json');
const keys: GatewayKeys | null = existsSync(keysFile) ? JSON.parse(readFileSync(keysFile, 'utf8')) : null;

const b64url = (b: Buffer | string) => Buffer.from(b).toString('base64url');

const gatewayKey = (k: GatewayKeys) =>
  createPrivateKey({ key: { kty: 'OKP', crv: 'Ed25519', d: k.receiptPrivate, x: k.receiptPublic }, format: 'jwk' });

const signReceipt = (key: KeyObject, kid: string, claims: Record<string, unknown>) => {
  const input = `${b64url(JSON.stringify({ alg: 'EdDSA', kid, typ: 'JWT' }))}.${b64url(JSON.stringify(claims))}`;
  return `${input}.${b64url(sign(null, Buffer.from(input), key))}`;
};

const decodePayload = (jws: string) => JSON.parse(Buffer.from(jws.split('.')[1], 'base64url').toString('utf8'));

// Starts like a JPEG (the client checks the type; the stub does not decode).
const PHOTO = Buffer.concat([Buffer.from([0xff, 0xd8, 0xff, 0xe0]), Buffer.alloc(2048, 7)]);

let seeded: SeededRegistration;

test.beforeAll(async ({ playwright }) => {
  test.skip(!keys, `no ${keysFile}; start the stack with scripts/e2e-stack.sh`);
  const api = await newApiContext(playwright);
  // The representative has no Japanese address, so a photo can be sent for them.
  seeded = await seedRegistration(api, {
    bookingReference: uniqueRef('photo'),
    plannedGuestCount: 1,
    guests: defaultGuests().slice(0, 1)
  });
  await api.dispose();
});

test('a guest without a Japanese address sends a passport photo from the edit link', async ({ page, context }) => {
  const k = keys as GatewayKeys;
  const watch = await watchPage(context, page);
  const uploads: { authorization: string | undefined; referer: string | undefined; bodyBytes: number }[] = [];

  const cors = { 'Access-Control-Allow-Origin': WEB_URL, 'Access-Control-Expose-Headers': 'X-Request-ID' };
  await page.route(`${k.origin}/v1/uploads`, async (route: Route) => {
    const request = route.request();
    if (request.method() === 'OPTIONS') {
      await route.fulfill({
        status: 204,
        headers: {
          ...cors,
          'Access-Control-Allow-Methods': 'POST, OPTIONS',
          'Access-Control-Allow-Headers': 'Authorization, Content-Type, X-Request-ID'
        }
      });
      return;
    }
    const headers = request.headers();
    const ticket = (headers.authorization ?? '').replace(/^Bearer /, '');
    const claims = decodePayload(ticket);
    const body = request.postDataBuffer() ?? Buffer.alloc(0);
    uploads.push({ authorization: headers.authorization, referer: headers.referer, bodyBytes: body.length });
    const receipt = signReceipt(gatewayKey(k), k.receiptKid, {
      iss: 'image-post-gateway',
      aud: claims.iss,
      jti: claims.jti,
      path: claims.path,
      byte_size: PHOTO.length,
      sha256: createHash('sha256').update(PHOTO).digest('hex'),
      width: 2400,
      height: 1700,
      stored_at: new Date().toISOString().replace(/\.\d+Z$/, 'Z'),
      iat: Math.floor(Date.now() / 1000)
    });
    await route.fulfill({
      status: 201,
      contentType: 'application/json',
      headers: cors,
      body: JSON.stringify({ upload_id: claims.jti, receipt, byte_size: PHOTO.length, width: 2400, height: 1700 })
    });
  });

  await page.goto(`/en/registration/manage#token=${encodeURIComponent(seeded.editToken)}`);
  const section = page.getByRole('region', { name: 'Passport photo (optional)', exact: true });
  await expect(section).toBeVisible();
  await expect(section.getByText('No photo sent yet.')).toBeVisible();

  // A HEIC file is refused before anything is sent.
  await section.locator('input[type=file]').setInputFiles({ name: 'p.heic', mimeType: 'image/heic', buffer: PHOTO });
  await expect(section.getByText('Please choose a JPEG, PNG or WebP image.')).toBeVisible();
  expect(uploads).toHaveLength(0);

  await section
    .locator('input[type=file]')
    .setInputFiles({ name: 'IMG_0001 Test Rep.jpg', mimeType: 'image/jpeg', buffer: PHOTO });
  await section.getByRole('button', { name: 'Send', exact: true }).click();
  await expect(section.getByText('Your photo has been sent.')).toBeVisible();
  await expect(section.getByText('1 photo sent')).toBeVisible();

  // The gateway got the short-lived ticket, never the edit token, and no Referer.
  expect(uploads).toHaveLength(1);
  expect(uploads[0].authorization).toMatch(/^Bearer [\w-]+\.[\w-]+\.[\w-]+$/);
  expect(uploads[0].authorization).not.toContain(seeded.editToken);
  expect(uploads[0].referer).toBeUndefined();
  expect(uploads[0].bodyBytes).toBeGreaterThan(PHOTO.length);

  // The ticket names this registration's folder and a name-derived file, and is signed for the gateway.
  const ticket = decodePayload((uploads[0].authorization ?? '').replace(/^Bearer /, ''));
  expect(ticket.aud).toBe('image-post-gateway');
  expect(ticket.path).toMatch(new RegExp(`^saku-no-ie/\\d{8}_${seeded.publicId}/Test_Rep_[0-9a-f]{8}_1\\.jpg$`));

  for (const url of watch.requestUrls) expect(url).not.toContain(seeded.editToken);
  expect(watch.cspViolations).toEqual([]);
  expect(unexpectedErrors(watch.consoleErrors)).toEqual([]);
});

test('a forged receipt is refused and nothing is recorded', async ({ page, context }) => {
  const k = keys as GatewayKeys;
  const watch = await watchPage(context, page);
  const cors = { 'Access-Control-Allow-Origin': WEB_URL };
  await page.route(`${k.origin}/v1/uploads`, async (route: Route) => {
    if (route.request().method() === 'OPTIONS') {
      await route.fulfill({
        status: 204,
        headers: { ...cors, 'Access-Control-Allow-Methods': 'POST', 'Access-Control-Allow-Headers': 'Authorization' }
      });
      return;
    }
    const claims = decodePayload((route.request().headers().authorization ?? '').replace(/^Bearer /, ''));
    // Right kid and claims, but not the gateway's key.
    const forged = signReceipt(generateKeyPairSync('ed25519').privateKey, k.receiptKid, {
      iss: 'image-post-gateway',
      aud: 'sakunoie',
      jti: claims.jti,
      path: claims.path,
      byte_size: 1,
      sha256: 'a'.repeat(64)
    });
    await route.fulfill({
      status: 201,
      contentType: 'application/json',
      headers: cors,
      body: JSON.stringify({ receipt: forged })
    });
  });

  await page.goto(`/en/registration/manage#token=${encodeURIComponent(seeded.editToken)}`);
  const section = page.getByRole('region', { name: 'Passport photo (optional)', exact: true });
  await expect(section.getByText('1 photo sent')).toBeVisible();
  await section.locator('input[type=file]').setInputFiles({ name: 'p.jpg', mimeType: 'image/jpeg', buffer: PHOTO });
  const receiptResponse = page.waitForResponse((r) => r.url().endsWith('/passport-image-receipts'));
  await section.getByRole('button', { name: 'Send', exact: true }).click();
  expect((await receiptResponse).status()).toBe(422);
  await expect(section.getByText('The photo could not be sent. Please try again.')).toBeVisible();
  await expect(section.getByText('1 photo sent')).toBeVisible();
  expect(watch.cspViolations).toEqual([]);
});
