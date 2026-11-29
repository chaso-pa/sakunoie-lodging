import { Container, Group, Paper, Stack, Text, ThemeIcon } from '@mantine/core';
import { IconInfoCircle } from '@tabler/icons-react';
import type { Metadata } from 'next';
import { getTranslations, setRequestLocale } from 'next-intl/server';
import { paths } from '@/config/paths';
import {
  ArrowLink,
  ContentPageHeader,
  FacilitySection,
  GuideCards,
  GuideFlow,
  loadPage,
  RuleCards,
  SectionNav
} from '@/features/public-site';
import type { Locale } from '@/i18n/routing';

type PageProps = { params: Promise<{ locale: string }> };

export async function generateMetadata({ params }: PageProps): Promise<Metadata> {
  const { meta } = await loadPage((await params).locale as Locale, 'guide');
  return { title: meta.title, description: meta.description };
}

/**
 * Guest guide, "flow + cards": the stay in order as a timeline, how to use things during the stay as
 * icon cards, the house rules and where to get help. Text comes from `content/{locale}/guide.md`.
 */
export default async function GuidePage({ params }: PageProps) {
  const locale = (await params).locale as Locale;
  setRequestLocale(locale);
  const t = await getTranslations({ locale, namespace: 'publicSite' });
  const { meta, body } = await loadPage(locale, 'guide');

  const nav = [
    { id: 'flow', title: meta.flow.title },
    { id: 'how-to', title: meta.howTo.title },
    { id: 'rules', title: meta.rules.title },
    { id: 'help', title: meta.help.title }
  ];

  return (
    <Container size={1100} py={{ base: 24, md: 56 }}>
      <Stack gap='clamp(1.75rem, 4vw, 2.75rem)'>
        <Stack gap='md'>
          <ContentPageHeader title={meta.title} intro={body} placeholder={meta.placeholder} />
          <SectionNav label={t('sectionNav')} items={nav} />
        </Stack>

        <FacilitySection id='flow' title={meta.flow.title}>
          <GuideFlow steps={meta.flow.steps} />
        </FacilitySection>

        <FacilitySection id='how-to' title={meta.howTo.title}>
          <Stack gap='md'>
            <Paper withBorder radius={14} p={{ base: 14, sm: 'md' }} bg='var(--mantine-color-forest-0)'>
              <Group gap='sm' align='flex-start' wrap='nowrap'>
                <ThemeIcon variant='transparent' color='forest' size={24}>
                  <IconInfoCircle size={22} aria-hidden stroke={1.7} />
                </ThemeIcon>
                <Text fz={{ base: 'sm', sm: 'md' }} lh={1.7}>
                  {meta.howTo.intro}
                </Text>
              </Group>
            </Paper>
            <GuideCards cards={meta.howTo.items} />
          </Stack>
        </FacilitySection>

        <FacilitySection id='rules' title={meta.rules.title}>
          <RuleCards rules={meta.rules.items} />
          <Group mt='md'>
            <ArrowLink href={paths.public.terms.getHref()}>{t('termsLink')}</ArrowLink>
          </Group>
        </FacilitySection>

        <FacilitySection id='help' title={meta.help.title}>
          <GuideCards
            cards={meta.help.items.map((item) => ({
              icon: item.icon,
              title: item.title,
              lines: [item.body],
              footer: item.homeLink ? (
                <ArrowLink href={paths.public.home.getHref()}>{item.homeLink}</ArrowLink>
              ) : undefined
            }))}
          />
        </FacilitySection>
      </Stack>
    </Container>
  );
}
