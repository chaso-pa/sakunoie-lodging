import { FeatureIcon } from '@/features/public-site/components/FeatureCard';
import classes from '@/features/public-site/components/guide/GuideFlow.module.scss';
import type { PageFrontMatter } from '@/features/public-site/utils/load-content';

type Props = { steps: PageFrontMatter<'guide'>['flow']['steps'] };

/**
 * The stay in order as a numbered timeline: a node per step on a rail, the step title with an
 * optional time tag, and short bullet points. ≥ md the steps sit side by side.
 */
export function GuideFlow({ steps }: Props) {
  return (
    <ol className={classes.flow}>
      {steps.map((step, i) => (
        <li key={step.title} className={classes.step} data-last={i === steps.length - 1 || undefined}>
          <div className={classes.head}>
            <span className={classes.node} aria-hidden>
              <FeatureIcon name={step.icon} size={20} />
            </span>
            <span className={classes.number}>{String(i + 1).padStart(2, '0')}</span>
          </div>
          <div className={classes.body}>
            <h3 className={classes.title}>
              {step.title}
              {step.time ? <span className={classes.time}>{step.time}</span> : null}
            </h3>
            <ul className={classes.items}>
              {step.items.map((item) => (
                <li key={item}>{item}</li>
              ))}
            </ul>
            {step.note ? <p className={classes.note}>{step.note}</p> : null}
          </div>
        </li>
      ))}
    </ol>
  );
}
