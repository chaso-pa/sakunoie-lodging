import { Container, Group, Paper, Stack, Text, ThemeIcon, Title } from '@mantine/core';
import { IconMessageCircle } from '@tabler/icons-react';
import type { Metadata } from 'next';
import { headers } from 'next/headers';
import { getTranslations, setRequestLocale } from 'next-intl/server';
import { paths } from '@/config/paths';
import { ArrowLink, ContentPageHeader, FaqList, loadPage, SectionNav } from '@/features/public-site';
import { faqJsonLd, serializeJsonLd } from '@/features/public-site/utils/faq-json-ld';
import type { Locale } from '@/i18n/routing';

type PageProps = { params: Promise<{ locale: string }> };

export async function generateMetadata({ params }: PageProps): Promise<Metadata> {
  const { meta } = await loadPage((await params).locale as Locale, 'faq');
  return { title: meta.title, description: meta.description };
}

/**
 * FAQ: category jump links, one accordion section per category, and a "not answered here" card. The
 * same questions go out as schema.org FAQPage JSON-LD (a data block, nonced like every inline script).
 */
export default async function FaqPage({ params }: PageProps) {
  const locale = (await params).locale as Locale;
  setRequestLocale(locale);
  const t = await getTranslations({ locale, namespace: 'publicSite' });
  const tNav = await getTranslations({ locale, namespace: 'nav' });
  const { meta, body } = await loadPage(locale, 'faq');
  const nonce = (await headers()).get('x-nonce') ?? undefined;

  return (
    <Container size={880} py={{ base: 24, md: 56 }}>
      <script
        type='application/ld+json'
        nonce={nonce}
        // biome-ignore lint/security/noDangerouslySetInnerHtml: JSON-LD from our own content, `<` escaped
        dangerouslySetInnerHTML={{ __html: serializeJsonLd(faqJsonLd(meta.categories)) }}
      />
      <Stack gap='clamp(1.75rem, 4vw, 2.75rem)'>
        <Stack gap='md'>
          <ContentPageHeader title={meta.title} intro={body || undefined} placeholder={meta.placeholder} />
          <SectionNav label={t('sectionNav')} items={meta.categories.map((c) => ({ id: c.id, title: c.title }))} />
        </Stack>

        <FaqList categories={meta.categories} />

        <Paper
          component='section'
          aria-labelledby='faq-contact-title'
          withBorder
          radius={16}
          p={{ base: 'md', sm: 'lg' }}
        >
          <Group gap='md' align='flex-start' wrap='nowrap'>
            <ThemeIcon variant='light' color='forest' size={44} radius='md' aria-hidden>
              <IconMessageCircle size={24} stroke={1.6} />
            </ThemeIcon>
            <Stack gap={6}>
              <Title order={2} id='faq-contact-title' fz={{ base: 18, sm: 20 }}>
                {meta.contact.title}
              </Title>
              <Text c='dimmed' lh={1.7}>
                {meta.contact.body}
              </Text>
              <Group gap='lg'>
                <ArrowLink href={paths.public.guide.getHref()}>{tNav('guide')}</ArrowLink>
                <ArrowLink href={paths.public.rates.getHref()}>{tNav('rates')}</ArrowLink>
              </Group>
            </Stack>
          </Group>
        </Paper>
      </Stack>
    </Container>
  );
}
