import { describe, expect, it } from 'vitest';
import { faqJsonLd, markdownToPlainText, serializeJsonLd } from '@/features/public-site/utils/faq-json-ld';

describe('FAQ structured data', () => {
  it('turns Markdown answers into plain text', () => {
    expect(markdownToPlainText('詳しくは[宿泊約款](/ja/terms)の**別表第2**を\nご確認ください。')).toBe(
      '詳しくは宿泊約款の別表第2を ご確認ください。'
    );
  });

  it('lists every question as a FAQPage entry', () => {
    const data = faqJsonLd([
      { id: 'a', icon: 'wifi', title: 'A', items: [{ q: 'Q1', a: 'A1' }] },
      { id: 'b', icon: 'car', title: 'B', items: [{ q: 'Q2', a: '[x](/y)' }] }
    ]);
    expect(data['@type']).toBe('FAQPage');
    expect(data.mainEntity.map((e) => [e.name, e.acceptedAnswer.text])).toEqual([
      ['Q1', 'A1'],
      ['Q2', 'x']
    ]);
  });

  it('never lets content close the script tag', () => {
    expect(serializeJsonLd({ a: '</script><script>alert(1)</script>' })).not.toContain('<');
  });
});
