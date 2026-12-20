import { afterEach, describe, expect, it, vi } from 'vitest';

const load = async () => {
  vi.resetModules();
  vi.stubEnv('NEXT_PUBLIC_API_BASE_URL', 'https://api.sakunoie.example');
  const client = await import('@/lib/api-client');
  const calls: { url: string; authorization: unknown; contentType: unknown; body: unknown; timeout?: number }[] = [];
  client.api.defaults.adapter = async (config) => {
    calls.push({
      url: client.api.getUri(config),
      authorization: config.headers.get('Authorization'),
      contentType: config.headers.get('Content-Type'),
      body: config.data,
      timeout: config.timeout
    });
    return { data: { guests: [] }, status: 200, statusText: 'OK', headers: {}, config };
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

  it('sends the photo as the raw body of one API call, with the edit token', async () => {
    const { uploadPassportPhoto, calls } = await load();
    const fetchMock = vi.fn();
    vi.stubGlobal('fetch', fetchMock);
    const file = photo();
    await uploadPassportPhoto('guest-1', file, 'edit-token');

    expect(fetchMock).not.toHaveBeenCalled();
    expect(calls).toHaveLength(1);
    expect(calls[0].url).toBe(
      'https://api.sakunoie.example/api/v1/guest-registrations/manage/guests/guest-1/passport-images'
    );
    expect(calls[0].authorization).toBe('Bearer edit-token');
    expect(calls[0].contentType).toBe('image/jpeg');
    // The file itself, not a form: its name (which may contain a name) is never sent.
    expect(calls[0].body).toBe(file);
    expect(calls[0].timeout).toBeGreaterThanOrEqual(60_000);
  });

  it('checks type and size before uploading', async () => {
    const { checkPhotoFile, PASSPORT_PHOTO_MAX_BYTES } = await load();
    expect(checkPhotoFile(photo())).toBeNull();
    expect(checkPhotoFile(new File(['x'], 'a.heic', { type: 'image/heic' }))).toBe('type');
    expect(
      checkPhotoFile(new File([new Uint8Array(PASSPORT_PHOTO_MAX_BYTES + 1)], 'a.jpg', { type: 'image/jpeg' }))
    ).toBe('size');
  });
});
