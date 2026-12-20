'use client';

import { Button, FileInput, Group, Stack, Text } from '@mantine/core';
import { IconPhotoUp } from '@tabler/icons-react';
import { useTranslations } from 'next-intl';
import { useId, useState } from 'react';
import { InfoBanner } from '@/components/InfoBanner';
import {
  checkPhotoFile,
  PASSPORT_PHOTO_TYPES,
  useUploadPassportPhoto
} from '@/features/registration/api/upload-passport-photo';
import type { ManageGuest, ManageSummary } from '@/features/registration/types/api';
import { ApiError } from '@/lib/api-client';

type PhotoErrorKey = 'type' | 'size' | 'unreadable' | 'limit' | 'busy' | 'unavailable' | 'failed';

/** Localized reason for a failed upload, by API status and error code. */
const photoErrorKey = (error: unknown): PhotoErrorKey => {
  if (!(error instanceof ApiError)) return 'failed';
  if (error.status === 413) return 'size';
  switch (error.code) {
    case 'image_unsupported_type':
      return 'type';
    case 'image_too_large':
      return 'size';
    case 'image_invalid':
      return 'unreadable';
    case 'upload_limit_reached':
      return 'limit';
    case 'rate_limited':
      return 'busy';
    case 'image_storage_unavailable':
      return 'unavailable';
  }
  return 'failed';
};

type Props = {
  guest: ManageGuest;
  /** The completion page passes the in-memory edit token; the manage page uses the session's. */
  editToken?: string;
  /** Lets the manage page end the session on 401/410; returns true when handled. */
  onError?: (error: unknown) => boolean;
  onUploaded?: (summary: ManageSummary) => void;
};

/**
 * Optional passport photo for a guest without a Japanese address. The photo goes to the host's
 * storage through the API and is never shown again here (no endpoint serves it).
 */
export function PassportPhotoUpload({ guest, editToken, onError, onUploaded }: Props) {
  const t = useTranslations('photo');
  const id = useId();
  const [file, setFile] = useState<File | null>(null);
  const [problem, setProblem] = useState<PhotoErrorKey | null>(null);
  const [done, setDone] = useState(false);
  const upload = useUploadPassportPhoto(editToken);

  const choose = (value: File | null) => {
    setDone(false);
    const issue = value ? checkPhotoFile(value) : null;
    setProblem(issue);
    setFile(issue ? null : value);
  };

  const submit = () => {
    if (!file) return;
    setProblem(null);
    upload.mutate(
      { guestPublicId: guest.public_id, file },
      {
        onSuccess: (summary) => {
          setFile(null);
          setDone(true);
          onUploaded?.(summary);
        },
        onError: (error) => {
          if (onError?.(error)) return;
          setProblem(photoErrorKey(error));
        }
      }
    );
  };

  return (
    <Stack gap='xs' component='section' aria-labelledby={`${id}-title`}>
      <Text fw={700} size='sm' id={`${id}-title`}>
        {t('title')}
      </Text>
      <Text size='sm' c='dimmed'>
        {t('intro')}
      </Text>
      <Text size='sm' aria-live='polite'>
        {guest.passport_images > 0 ? t('sent', { count: guest.passport_images }) : t('none')}
      </Text>
      <Group gap='sm' align='flex-end' wrap='wrap'>
        <FileInput
          label={t('choose')}
          placeholder={t('placeholder')}
          accept={PASSPORT_PHOTO_TYPES.join(',')}
          value={file}
          onChange={choose}
          clearable
          disabled={upload.isPending}
          leftSection={<IconPhotoUp size={18} aria-hidden />}
          style={{ flex: '1 1 240px' }}
        />
        <Button onClick={submit} disabled={!file} loading={upload.isPending}>
          {t('send')}
        </Button>
      </Group>
      {problem ? (
        <InfoBanner tone='error' announce='assertive'>
          <Text size='sm'>{t(`errors.${problem}`)}</Text>
        </InfoBanner>
      ) : null}
      {done ? (
        <InfoBanner tone='success' announce='polite'>
          <Text size='sm'>{t('done')}</Text>
        </InfoBanner>
      ) : null}
    </Stack>
  );
}
