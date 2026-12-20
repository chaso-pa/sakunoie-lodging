import '@/features/registration/api/manage-auth';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { imageGatewayOrigin } from '@/config/image-gateway';
import { manageSummaryQueryKey } from '@/features/registration/api/get-manage-summary';
import type { ManageSummary, PassportImageTicket } from '@/features/registration/types/api';
import { ApiError, api } from '@/lib/api-client';

/**
 * Passport photo upload (docs/image-post-gateway.md §2): ticket from the API → the photo to
 * image-post-gateway with the ticket → the gateway's signed receipt back to the API. The edit token
 * goes only to the API; the gateway only ever sees the short-lived ticket.
 */

export const PASSPORT_PHOTO_TYPES = ['image/jpeg', 'image/png', 'image/webp'] as const;
/** Matches the API's ticket max_bytes (15 MiB). */
export const PASSPORT_PHOTO_MAX_BYTES = 15 * 1024 * 1024;

/** The upload UI is offered only when this build knows the gateway origin (the CSP needs it). */
export const passportPhotoUploadAvailable = (summary: ManageSummary) =>
  Boolean(imageGatewayOrigin) && summary.passport_image_upload_enabled;

export type PhotoFileProblem = 'type' | 'size';

export const checkPhotoFile = (file: File): PhotoFileProblem | null => {
  if (!(PASSPORT_PHOTO_TYPES as readonly string[]).includes(file.type)) return 'type';
  if (file.size > PASSPORT_PHOTO_MAX_BYTES) return 'size';
  return null;
};

const authHeaders = (editToken?: string) => (editToken ? { Authorization: `Bearer ${editToken}` } : undefined);

const requestTicket = (guestPublicId: string, editToken?: string) =>
  api
    .post<PassportImageTicket>(
      `/guest-registrations/manage/guests/${encodeURIComponent(guestPublicId)}/passport-image-tickets`,
      undefined,
      { headers: authHeaders(editToken) }
    )
    .then((r) => r.data);

/** Only the configured gateway origin may receive a photo, whatever the API returned. */
const gatewayUploadUrl = (uploadUrl: string): string => {
  const url = new URL(uploadUrl);
  if (!imageGatewayOrigin || url.origin !== imageGatewayOrigin) {
    throw new ApiError(0, 'upload_unavailable', 'upload_url is not the configured gateway origin', [], null);
  }
  return url.href;
};

const uploadToGateway = async (ticket: PassportImageTicket, file: File): Promise<string> => {
  const form = new FormData();
  form.append('file', file, 'photo');
  let response: Response;
  try {
    response = await fetch(gatewayUploadUrl(ticket.upload_url), {
      method: 'POST',
      headers: { Authorization: `Bearer ${ticket.ticket}` },
      body: form,
      credentials: 'omit',
      cache: 'no-store',
      referrerPolicy: 'no-referrer'
    });
  } catch (error) {
    if (error instanceof ApiError) throw error;
    throw new ApiError(0, 'network_error', 'gateway unreachable', [], null);
  }
  const data: unknown = await response.json().catch(() => null);
  const record = (data ?? {}) as { receipt?: unknown; code?: unknown; request_id?: unknown };
  if (!response.ok || typeof record.receipt !== 'string') {
    const code = typeof record.code === 'string' ? record.code : 'unknown_error';
    const requestId = typeof record.request_id === 'string' ? record.request_id : null;
    throw new ApiError(response.status, code, 'gateway upload failed', [], requestId);
  }
  return record.receipt;
};

const recordReceipt = (receipt: string, editToken?: string) =>
  api
    .post<ManageSummary>(
      '/guest-registrations/manage/passport-image-receipts',
      { receipt },
      {
        headers: authHeaders(editToken)
      }
    )
    .then((r) => r.data);

export const uploadPassportPhoto = async (guestPublicId: string, file: File, editToken?: string) => {
  const ticket = await requestTicket(guestPublicId, editToken);
  const receipt = await uploadToGateway(ticket, file);
  return recordReceipt(receipt, editToken);
};

/**
 * `editToken` is passed only by the completion page (the token is in memory there); the manage page
 * uses the session's token through the registered provider.
 */
export const useUploadPassportPhoto = (editToken?: string) => {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ guestPublicId, file }: { guestPublicId: string; file: File }) =>
      uploadPassportPhoto(guestPublicId, file, editToken),
    onSuccess: (summary) => {
      if (!editToken) queryClient.setQueryData(manageSummaryQueryKey, summary);
    }
  });
};
