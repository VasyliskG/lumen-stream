import type { ReactNode } from 'react';
import { timezone } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { periods, usePeriod } from './period.ts';

export function PeriodSelect() {
  const t = useMessages();
  const [days, setDays] = usePeriod();
  return (
    <div className="filter">
      <label htmlFor="days">{t.studio.stats.period}</label>
      <select id="days" value={days} onChange={({ target }) => setDays(target.value)}>
        {periods.map((value) => (
          <option key={value} value={value}>
            {t.studio.stats.days(value)}
          </option>
        ))}
      </select>
    </div>
  );
}

type Total = {
  name: string;
  /** null means that there are too few viewers. */
  now: number | null;
  before: number | null;
  isShare?: boolean;
};

export function Totals({ items }: { items: Total[] }) {
  const t = useMessages();

  const show = (value: number, isShare?: boolean) =>
    isShare ? t.format.percent(value) : t.format.number(value);

  function change({ now, before, isShare }: Total): string | undefined {
    // A share of a share would confuse, and nothing can be compared with zero.
    if (isShare || now === null || !before) return undefined;
    const part = (now - before) / before;
    return (part > 0 ? '+' : '') + t.format.percent(part);
  }

  return (
    <dl className="totals">
      {items.map((item) => (
        <div key={item.name}>
          <dt>{item.name}</dt>
          <dd className="total-value">
            {item.now === null ? '—' : show(item.now, item.isShare)}{' '}
            {change(item) && <span className="total-change">{change(item)}</span>}
          </dd>
          <dd className="total-before">
            {item.now === null
              ? t.studio.stats.fewViewers
              : item.before !== null && t.studio.stats.before(show(item.before, item.isShare))}
          </dd>
        </div>
      ))}
    </dl>
  );
}

/** The rules behind the numbers. */
export function HowCounted({ allTime, children }: { allTime: string; children?: ReactNode }) {
  const t = useMessages();
  return (
    <details className="stats">
      <summary>{t.studio.stats.howCounted}</summary>
      <ul className="stats-rules">
        <li>{allTime}</li>
        <li>{t.studio.stats.signedInOnly}</li>
        <li>{t.studio.stats.viewRule}</li>
        <li>{t.studio.stats.historyRule}</li>
        <li>{t.studio.stats.dayRule(timezone())}</li>
        {children}
        <li>{t.studio.stats.privacyRule}</li>
      </ul>
    </details>
  );
}
