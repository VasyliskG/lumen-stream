import type { CSSProperties } from 'react';
import type { Threshold } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { categoryLabel, partLabel } from './findings.ts';
import { toPercent } from './thresholdInput.ts';

type ScaleProps = {
  /** From 0 to 100. */
  review: number;
  reject: number;
  /** The confidence of the model. */
  value?: number;
};

/** The zones "let through", "to a moderator" and "reject" on one line. It repeats the
 * text beside it, so screen readers skip it. */
export function Scale({ review, reject, value }: ScaleProps) {
  const style = { '--review': `${review}%`, '--reject': `${reject}%` } as CSSProperties;
  return (
    <div className="scale" style={style} aria-hidden="true">
      {value !== undefined && <span className="scale-value" style={{ left: `${value}%` }} />}
    </div>
  );
}

/** The names of the zones with their limits. */
export function Zones({ review, reject }: Omit<ScaleProps, 'value'>) {
  const t = useMessages();
  return (
    <ul className="zones" aria-label={t.moderation.zones}>
      <li className="zone-allow">{t.moderation.zoneAllow(review)}</li>
      <li className="zone-review">{t.moderation.zoneReview(review, reject)}</li>
      <li className="zone-reject">{t.moderation.zoneReject(reject)}</li>
    </ul>
  );
}

type ScoreProps = {
  label: string;
  category: string;
  /** From 0 to 1. */
  confidence: number;
  /** Nothing until the thresholds are known. */
  threshold?: Omit<Threshold, 'category'>;
};

/** How sure the model is, against the thresholds that work now. */
export function Score({ label, category, confidence, threshold }: ScoreProps) {
  const t = useMessages();
  const zones = threshold && {
    review: toPercent(threshold.reviewAt),
    reject: toPercent(threshold.rejectAt),
  };
  return (
    <li className="score">
      <p className="score-name">
        <span>{t.moderation.finding(partLabel(t, label), categoryLabel(t, category))}</span>
        <strong>{t.format.percent(confidence)}</strong>
      </p>
      {zones && (
        <>
          <Scale {...zones} value={toPercent(confidence)} />
          <Zones {...zones} />
        </>
      )}
    </li>
  );
}
