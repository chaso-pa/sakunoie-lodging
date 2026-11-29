import type { PageFrontMatter } from '@/features/public-site/utils/load-content';

/** Markdown answer → plain text for structured data: links keep their text, emphasis marks go. */
export const markdownToPlainText = (markdown: string) =>
  markdown
    .replace(/!?\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/[*_`]+/g, '')
    .replace(/^#+\s*/gm, '')
    .replace(/\s+/g, ' ')
    .trim();

/** schema.org FAQPage for search engines, built from the same questions the page shows. */
export const faqJsonLd = (categories: PageFrontMatter<'faq'>['categories']) => ({
  '@context': 'https://schema.org',
  '@type': 'FAQPage',
  mainEntity: categories.flatMap((c) =>
    c.items.map((item) => ({
      '@type': 'Question',
      name: item.q,
      acceptedAnswer: { '@type': 'Answer', text: markdownToPlainText(item.a) }
    }))
  )
});

/** JSON for an inline `<script type="application/ld+json">`: `<` is escaped so no text can close the tag. */
export const serializeJsonLd = (data: unknown) => JSON.stringify(data).replace(/</g, '\\u003c');
