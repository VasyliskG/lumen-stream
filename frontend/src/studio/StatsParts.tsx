import { type ReactNode, type SubmitEvent, useState } from 'react';
import { timezone } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { downloadCsv, type CsvValue } from './csv.ts';
import { dateBefore, periods, usePeriod } from './period.ts';

/** The server answers for at most ten years. */
const mostDays = 3659;

export function PeriodSelect() {
  const t = useMessages();
  const [period, setPeriod] = usePeriod();
  const [isOwn, setOwn] = useState('from' in period);
  const value = isOwn ? 'own' : 'days' in period ? period.days : 'all';
  const own = 'from' in period ? period : { from: dateBefore(27), to: dateBefore(0) };

  function choose(value: string) {
    setOwn(value === 'own');
    const days = periods.find((days) => String(days) === value);
    if (days) setPeriod({ days });
    if (value === 'all') setPeriod({ allTime: true });
  }

  function show(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const dates = [data.get('from') as string, data.get('to') as string];
    const [from = '', to = ''] = dates.sort();
    setPeriod({ from, to });
  }

  return (
    <div className="period">
      <div className="filter">
        <label htmlFor="days">{t.studio.stats.period}</label>
        <select id="days" value={value} onChange={({ target }) => choose(target.value)}>
          {periods.map((value) => (
            <option key={value} value={value}>
              {t.studio.stats.days(value)}
            </option>
          ))}
          <option value="all">{t.studio.stats.allTime}</option>
          <option value="own">{t.studio.stats.ownPeriod}</option>
        </select>
      </div>
      {isOwn && (
        <form key={`${own.from} ${own.to}`} className="period-own" onSubmit={show}>
          {(['from', 'to'] as const).map((name) => (
            <label key={name}>
              {t.studio.stats[name]}
              <input
                type="date"
                name={name}
                required
                min={dateBefore(mostDays)}
                max={dateBefore(0)}
                defaultValue={own[name]}
              />
            </label>
          ))}
          <button type="submit" className="button button-quiet">
            {t.studio.stats.show}
          </button>
        </form>
      )}
    </div>
  );
}

type Total = {
  name: string;
  /** What the number means, in one sentence. */
  about: string;
  /** null means that the number is not shown. */
  now: number | null;
  /** Without it there is nothing to compare with. */
  before?: number | null;
  isShare?: boolean;
  /** Stands in place of the number before. */
  note?: string;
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

  function remark({ now, before, isShare, note }: Total): string | undefined {
    if (note !== undefined) return note;
    if (now === null) return t.studio.stats.fewViewers;
    return before == null ? undefined : t.studio.stats.before(show(before, isShare));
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
          <dd className="total-before">{remark(item)}</dd>
          <dd className="total-about">{item.about}</dd>
        </div>
      ))}
    </dl>
  );
}

type SectionProps = { title: string; about: string; children: ReactNode };

/** A part of the page with a short explanation of its numbers. */
export function Section({ title, about, children }: SectionProps) {
  return (
    <section className="stats-section">
      <h2>{title}</h2>
      <p className="stats-about">{about}</p>
      {children}
    </section>
  );
}

/** The name of the file tells what is inside. */
export function CsvButton({ name, rows }: { name: string; rows: CsvValue[][] }) {
  const t = useMessages();
  return (
    <button
      type="button"
      className="link-button"
      aria-label={t.studio.stats.csvOf(name)}
      onClick={() => downloadCsv(name, rows)}
    >
      {t.studio.stats.csv}
    </button>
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
        <li>{t.studio.stats.groupRule}</li>
      </ul>
    </details>
  );
}
