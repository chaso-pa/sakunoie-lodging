// Stand-in for image-post-gateway in the E2E stack (scripts/e2e-stack.sh): the API relays passport
// photos here. It verifies the API's Ed25519 ticket and answers like the gateway, signing receipts with
// the per-run key in image-gateway.json. Photos are counted, never stored.
//
//   node e2e/fake-image-gateway.mjs <image-gateway.json>     (listens on 127.0.0.1:8190)
//
// Markers in the photo bytes pick an answer: E2E-UNREADABLE → 422 image_invalid, E2E-DOWN → 502
// storage_unavailable, E2E-FORGE → a receipt signed with a key the API does not trust.
// GET /__e2e/uploads returns what the relay sent (for assertions; test only).
import { createHash, createPrivateKey, createPublicKey, generateKeyPairSync, sign, verify } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { createServer } from 'node:http';

const keys = JSON.parse(readFileSync(process.argv[2], 'utf8'));
const ticketKey = createPublicKey({ key: { kty: 'OKP', crv: 'Ed25519', x: keys.ticketPublic }, format: 'jwk' });
const receiptKey = createPrivateKey({
  key: { kty: 'OKP', crv: 'Ed25519', d: keys.receiptPrivate, x: keys.receiptPublic },
  format: 'jwk'
});
const b64url = (b) => Buffer.from(b).toString('base64url');
const uploads = [];

const verifyTicket = (jws) => {
  const [h, p, s] = (jws ?? '').split('.');
  if (!h || !p || !s) return null;
  const header = JSON.parse(Buffer.from(h, 'base64url'));
  if (header.alg !== 'EdDSA' || header.kid !== keys.ticketKid) return null;
  if (!verify(null, Buffer.from(`${h}.${p}`), ticketKey, Buffer.from(s, 'base64url'))) return null;
  const claims = JSON.parse(Buffer.from(p, 'base64url'));
  return claims.aud === 'image-post-gateway' && claims.exp * 1000 > Date.now() ? claims : null;
};

const signReceipt = (key, claims) => {
  const input = `${b64url(JSON.stringify({ alg: 'EdDSA', kid: keys.receiptKid, typ: 'JWT' }))}.${b64url(JSON.stringify(claims))}`;
  return `${input}.${b64url(sign(null, Buffer.from(input), key))}`;
};

const json = (res, status, body) => {
  res.writeHead(status, { 'content-type': 'application/json' });
  res.end(JSON.stringify(body));
};
const fail = (res, status, code) => json(res, status, { code, message: code, details: [], request_id: 'fake-gw' });

createServer((req, res) => {
  if (req.method === 'GET' && req.url === '/healthz') return json(res, 200, { status: 'ok' });
  if (req.method === 'GET' && req.url === '/__e2e/uploads') return json(res, 200, uploads);
  if (req.method !== 'POST' || req.url !== '/v1/uploads') return fail(res, 404, 'not_found');
  const chunks = [];
  req.on('data', (c) => chunks.push(c));
  req.on('end', () => {
    const body = Buffer.concat(chunks);
    const claims = verifyTicket((req.headers.authorization ?? '').replace(/^Bearer /, ''));
    uploads.push({
      ticketValid: Boolean(claims),
      iss: claims?.iss,
      path: claims?.path,
      origin: req.headers.origin ?? null,
      referer: req.headers.referer ?? null,
      bytes: body.length
    });
    if (!claims) return fail(res, 401, 'ticket_invalid');
    const text = body.toString('latin1');
    if (text.includes('E2E-UNREADABLE')) return fail(res, 422, 'image_invalid');
    if (text.includes('E2E-DOWN')) return fail(res, 502, 'storage_unavailable');
    const key = text.includes('E2E-FORGE') ? generateKeyPairSync('ed25519').privateKey : receiptKey;
    const receipt = signReceipt(key, {
      iss: 'image-post-gateway',
      aud: claims.iss,
      jti: claims.jti,
      path: claims.path,
      byte_size: body.length,
      sha256: createHash('sha256').update(body).digest('hex'),
      width: 2400,
      height: 1700,
      stored_at: new Date().toISOString().replace(/\.\d+Z$/, 'Z'),
      iat: Math.floor(Date.now() / 1000)
    });
    json(res, 201, { upload_id: claims.jti, receipt, byte_size: body.length, width: 2400, height: 1700 });
  });
}).listen(8190, '127.0.0.1');
