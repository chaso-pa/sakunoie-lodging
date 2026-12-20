import '@/features/registration/api/manage-auth';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { manageSummaryQueryKey } from '@/features/registration/api/get-manage-summary';
import type { ManageSummary } from '@/features/registration/types/api';
import { api } from '@/lib/api-client';

/**
 * Passport photo upload: the photo is the raw body of one API call; the API stores it in the host's
 * storage and answers with the updated summary. The browser never talks to anything but the API.
 */

export const PASSPORT_PHOTO_TYPES = ['image/jpeg', 'image/png', 'image/webp'] as const;
/** Matches the API's limit (15 MiB; larger bodies get 413). */
export const PASSPORT_PHOTO_MAX_BYTES = 15 * 1024 * 1024;
/** Re-encoding and storing a large photo can take a while. */
const UPLOAD_TIMEOUT_MS = 90_000;

export const passportPhotoUploadAvailable = (summary: ManageSummary) => summary.passport_image_upload_enabled;

export type PhotoFileProblem = 'type' | 'size';

export const checkPhotoFile = (file: File): PhotoFileProblem | null => {
  if (!(PASSPORT_PHOTO_TYPES as readonly string[]).includes(file.type)) return 'type';
  if (file.size > PASSPORT_PHOTO_MAX_BYTES) return 'size';
  return null;
};

/**
 * `editToken` is passed only by the completion page (the token is in memory there); the manage page
 * uses the session's token through the registered provider. The file name is not sent.
 */
export const uploadPassportPhoto = (guestPublicId: string, file: File, editToken?: string) =>
  api
    .post<ManageSummary>(
      `/guest-registrations/manage/guests/${encodeURIComponent(guestPublicId)}/passport-images`,
      file,
      {
        headers: {
          'Content-Type': file.type || 'application/octet-stream',
          ...(editToken ? { Authorization: `Bearer ${editToken}` } : {})
        },
        timeout: UPLOAD_TIMEOUT_MS
      }
    )
    .then((r) => r.data);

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
