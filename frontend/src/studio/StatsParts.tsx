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

  function comparison({ now, before, isShare }: Total): string {
    if (now === null) return t.studio.stats.fewViewers;
    if (before === null) return '';
    if (isShare) return t.studio.stats.before(t.format.percent(before));
    if (before === 0) return t.studio.stats.before(t.format.number(before));
    const change = (now - before) / before;
    return t.studio.stats.beforeWithChange(
      t.format.number(before),
      (change > 0 ? '+' : '') + t.format.percent(change),
    );
  }

  return (
    <dl className="totals">
      {items.map((item) => (
        <div key={item.name}>
          <dt>{item.name}</dt>
          <dd className="total-value">
            {item.now === null
              ? '—'
              : item.isShare
                ? t.format.percent(item.now)
                : t.format.number(item.now)}
          </dd>
          <dd className="total-before">{comparison(item)}</dd>
        </div>
      ))}
    </dl>
  );
}

/** The rules behind the numbers. */
export function HowCounted({ allTime, children }: { allTime: string; children?: ReactNode }) {
  const t = useMessages();
  return (
    <section className="stats-section">
      <h2>{t.studio.stats.howCounted}</h2>
      <ul className="stats-rules">
        <li>{allTime}</li>
        <li>{t.studio.stats.signedInOnly}</li>
        <li>{t.studio.stats.viewRule}</li>
        <li>{t.studio.stats.historyRule}</li>
        <li>{t.studio.stats.dayRule(timezone())}</li>
        {children}
        <li>{t.studio.stats.privacyRule}</li>
      </ul>
    </section>
  );
}
