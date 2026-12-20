import { describe, expect, it } from 'vitest';
import { parseImageGatewayUrl } from '@/config/image-gateway';

describe('parseImageGatewayUrl', () => {
  it('returns the origin, or undefined when unset', () => {
    expect(parseImageGatewayUrl('https://upload.sakunoie.example')).toBe('https://upload.sakunoie.example');
    expect(parseImageGatewayUrl('https://upload.sakunoie.example/')).toBe('https://upload.sakunoie.example');
    expect(parseImageGatewayUrl('http://127.0.0.1:18090')).toBe('http://127.0.0.1:18090');
    expect(parseImageGatewayUrl(undefined)).toBeUndefined();
    expect(parseImageGatewayUrl('  ')).toBeUndefined();
  });

  it('rejects anything but an http(s) origin', () => {
    for (const bad of [
      'upload.sakunoie.example',
      'https://upload.sakunoie.example/v1/uploads',
      'https://upload.sakunoie.example?x=1',
      'https://user:pw@upload.sakunoie.example',
      'ftp://upload.sakunoie.example'
    ]) {
      expect(() => parseImageGatewayUrl(bad), bad).toThrow();
    }
  });
});
