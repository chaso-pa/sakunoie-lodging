import type { ReactNode } from 'react';
import { FeatureIcon } from '@/features/public-site/components/FeatureCard';
import classes from '@/features/public-site/components/guide/GuideCards.module.scss';

type Card = { icon: string; title: string; lines: string[]; footer?: ReactNode };

/** Icon cards with a short title and a few lines each: one column on phones, 2–3 per row above. */
export function GuideCards({ cards }: { cards: Card[] }) {
  return (
    <ul className={classes.grid}>
      {cards.map((c) => (
        <li key={c.title} className={classes.card}>
          <div className={classes.head}>
            <span className={classes.icon}>
              <FeatureIcon name={c.icon} size={22} />
            </span>
            <h3 className={classes.title}>{c.title}</h3>
          </div>
          <ul className={classes.lines}>
            {c.lines.map((line) => (
              <li key={line}>{line}</li>
            ))}
          </ul>
          {c.footer ? <div className={classes.footer}>{c.footer}</div> : null}
        </li>
      ))}
    </ul>
  );
}
