import { Accordion, AccordionControl, AccordionItem, AccordionPanel } from '@mantine/core';
import { FeatureIcon } from '@/features/public-site/components/FeatureCard';
import { FacilitySection } from '@/features/public-site/components/facility/FacilitySection';
import { MarkdownContent } from '@/features/public-site/components/MarkdownContent';
import type { PageFrontMatter } from '@/features/public-site/utils/load-content';

type Props = { categories: PageFrontMatter<'faq'>['categories'] };

/** Categorized FAQ (DESIGN §5.5): one anchored section per category, answers are Markdown. */
export function FaqList({ categories }: Props) {
  return categories.map((category) => (
    <FacilitySection
      key={category.id}
      id={category.id}
      title={category.title}
      icon={<FeatureIcon name={category.icon} size={22} />}
    >
      <Accordion
        variant='separated'
        radius='md'
        multiple
        styles={{
          // White cards with a hairline, open or closed (Mantine's closed default is grey on our beige canvas).
          item: { background: 'var(--sakunoie-surface)', border: '1px solid var(--sakunoie-border)' },
          control: { fontWeight: 600 }
        }}
      >
        {category.items.map((item, i) => (
          <AccordionItem key={item.q} value={`${category.id}-${i}`}>
            <AccordionControl>{item.q}</AccordionControl>
            <AccordionPanel>
              <MarkdownContent>{item.a}</MarkdownContent>
            </AccordionPanel>
          </AccordionItem>
        ))}
      </Accordion>
    </FacilitySection>
  ));
}
