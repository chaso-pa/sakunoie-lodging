/**
 * image-post-gateway, where guests' passport photos are uploaded (docs/image-post-gateway.md §4.4).
 *
 * `NEXT_PUBLIC_IMAGE_GATEWAY_URL` (inlined at build time) is the gateway origin, e.g.
 * `https://upload.sakunoie.example`. It must be the origin the API puts in `upload_url`: the CSP allows
 * only this origin in `connect-src` on the registration pages, and the client refuses any other upload URL.
 * Unset: the photo upload UI is not shown, whatever the API says.
 */
export const parseImageGatewayUrl = (value: string | undefined): string | undefined => {
  const raw = value?.trim();
  if (!raw) return undefined;
  let url: URL;
  try {
    url = new URL(raw);
  } catch {
    throw new Error(`NEXT_PUBLIC_IMAGE_GATEWAY_URL is not a URL: ${raw}`);
  }
  if (
    (url.protocol !== 'https:' && url.protocol !== 'http:') ||
    url.username ||
    url.password ||
    url.search ||
    url.hash ||
    url.pathname !== '/'
  ) {
    throw new Error(
      `NEXT_PUBLIC_IMAGE_GATEWAY_URL must be an origin such as https://upload.sakunoie.example, got ${raw}`
    );
  }
  return url.origin;
};

export const imageGatewayOrigin = parseImageGatewayUrl(process.env.NEXT_PUBLIC_IMAGE_GATEWAY_URL);
