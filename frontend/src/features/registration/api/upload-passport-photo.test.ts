import { afterEach, describe, expect, it, vi } from 'vitest';

const ticket = {
  ticket: 'signed-ticket',
  upload_url: 'https://upload.sakunoie.example/v1/uploads',
  upload_public_id: '00000000-0000-4000-8000-000000000001',
  expires_at: '2026-12-01T00:10:00Z',
  max_bytes: 15 * 1024 * 1024
};

const load = async (gateway: string | undefined) => {
  vi.resetModules();
  if (gateway !== undefined) vi.stubEnv('NEXT_PUBLIC_IMAGE_GATEWAY_URL', gateway);
  vi.stubEnv('NEXT_PUBLIC_API_BASE_URL', 'https://api.sakunoie.example');
  const client = await import('@/lib/api-client');
  const calls: { url: string; authorization: unknown; body: unknown }[] = [];
  client.api.defaults.adapter = async (config) => {
    calls.push({
      url: client.api.getUri(config),
      authorization: config.headers.get('Authorization'),
      body: config.data
    });
    const data = config.url?.endsWith('/passport-image-tickets') ? ticket : { guests: [] };
    return { data, status: 200, statusText: 'OK', headers: {}, config };
  };
  const mod = await import('@/features/registration/api/upload-passport-photo');
  return { ...mod, calls };
};

const photo = () => new File([new Uint8Array([0xff, 0xd8, 0xff])], 'IMG_0001 Yamada.jpg', { type: 'image/jpeg' });

describe('uploadPassportPhoto', () => {
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
    vi.resetModules();
  });

  it('sends the ticket (not the edit token) to the gateway and the receipt to the API', async () => {
    const { uploadPassportPhoto, calls } = await load('https://upload.sakunoie.example');
    const fetchMock = vi.fn(
      async (_url: string, _init: RequestInit) =>
        new Response(JSON.stringify({ receipt: 'signed-receipt', upload_id: ticket.upload_public_id }), { status: 201 })
    );
    vi.stubGlobal('fetch', fetchMock);

    await uploadPassportPhoto('guest-1', photo(), 'edit-token');

    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe('https://upload.sakunoie.example/v1/uploads');
    expect(new Headers(init.headers).get('Authorization')).toBe('Bearer signed-ticket');
    expect(init.credentials).toBe('omit');
    expect(init.referrerPolicy).toBe('no-referrer');
    // The original file name (which may contain a name) is not sent.
    expect((init.body as FormData).get('file')).toBeInstanceOf(File);
    expect(((init.body as FormData).get('file') as File).name).toBe('photo');

    expect(calls.map((c) => [c.url, c.authorization])).toEqual([
      [
        'https://api.sakunoie.example/api/v1/guest-registrations/manage/guests/guest-1/passport-image-tickets',
        'Bearer edit-token'
      ],
      ['https://api.sakunoie.example/api/v1/guest-registrations/manage/passport-image-receipts', 'Bearer edit-token']
    ]);
    expect(JSON.parse(calls[1].body as string)).toEqual({ receipt: 'signed-receipt' });
  });

  it('refuses an upload_url outside the configured gateway origin', async () => {
    const { uploadPassportPhoto } = await load('https://other.sakunoie.example');
    const fetchMock = vi.fn();
    vi.stubGlobal('fetch', fetchMock);
    await expect(uploadPassportPhoto('guest-1', photo(), 'edit-token')).rejects.toMatchObject({
      code: 'upload_unavailable'
    });
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('turns a gateway error envelope into an ApiError with its code', async () => {
    const { uploadPassportPhoto, calls } = await load('https://upload.sakunoie.example');
    vi.stubGlobal(
      'fetch',
      vi.fn(
        async () =>
          new Response(JSON.stringify({ code: 'image_invalid', message: 'x', details: [], request_id: 'r1' }), {
            status: 422
          })
      )
    );
    await expect(uploadPassportPhoto('guest-1', photo(), 'edit-token')).rejects.toMatchObject({
      status: 422,
      code: 'image_invalid',
      requestId: 'r1'
    });
    expect(calls).toHaveLength(1);
  });

  it('checks type and size before uploading', async () => {
    const { checkPhotoFile, PASSPORT_PHOTO_MAX_BYTES } = await load('https://upload.sakunoie.example');
    expect(checkPhotoFile(photo())).toBeNull();
    expect(checkPhotoFile(new File(['x'], 'a.heic', { type: 'image/heic' }))).toBe('type');
    expect(
      checkPhotoFile(new File([new Uint8Array(PASSPORT_PHOTO_MAX_BYTES + 1)], 'a.jpg', { type: 'image/jpeg' }))
    ).toBe('size');
  });
});
