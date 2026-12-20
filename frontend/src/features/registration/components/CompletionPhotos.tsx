'use client';

import { Badge, Card, Stack, Text, Title } from '@mantine/core';
import { useQueryClient } from '@tanstack/react-query';
import { useTranslations } from 'next-intl';
import { imageGatewayOrigin } from '@/config/image-gateway';
import { useCompletionSummary } from '@/features/registration/api/get-manage-summary';
import { passportPhotoUploadAvailable } from '@/features/registration/api/upload-passport-photo';
import { PassportPhotoUpload } from '@/features/registration/components/PassportPhotoUpload';

/**
 * Right after registering, guests without a Japanese address can send passport photos with the new
 * edit token (held in memory by the wizard store). Hidden when the upload is not configured or no
 * guest needs it; failures here only point to the edit link.
 */
export function CompletionPhotos({
  registrationPublicId,
  editToken
}: {
  registrationPublicId: string;
  editToken: string;
}) {
  const t = useTranslations();
  const queryClient = useQueryClient();
  const queryKey = ['registration', 'completion-summary', registrationPublicId] as const;
  const summary = useCompletionSummary(registrationPublicId, editToken, Boolean(imageGatewayOrigin));

  if (!summary.data || !passportPhotoUploadAvailable(summary.data)) return null;
  const guests = summary.data.guests.filter((g) => g.can_upload_passport_image);
  if (guests.length === 0) return null;

  return (
    <Card padding='lg' component='section' aria-labelledby='completion-photo-title'>
      <Stack gap='md'>
        <Title order={2} fz='xl' id='completion-photo-title'>
          {t('photo.completionTitle')}
        </Title>
        <Text size='sm'>{t('photo.completionBody')}</Text>
        {guests.map((guest) => (
          <Card key={guest.public_id} padding='md' bg='var(--sakunoie-surface-muted)' withBorder={false}>
            <Stack gap='sm'>
              <Badge variant='outline' color={guest.is_representative ? 'forest' : 'gray'} size='lg'>
                {guest.is_representative ? t('manage.representative') : t('manage.companion')}
              </Badge>
              <Text size='sm'>{guest.full_name_masked}</Text>
              <PassportPhotoUpload
                guest={guest}
                editToken={editToken}
                onUploaded={(next) => queryClient.setQueryData(queryKey, next)}
              />
            </Stack>
          </Card>
        ))}
      </Stack>
    </Card>
  );
}
