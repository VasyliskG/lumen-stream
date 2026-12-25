import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { moderationStatsQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { categoryLabel } from './findings.ts';

/** How the automatic check works and how often moderators agree with it. */
export function Stats() {
  const t = useMessages();
  const [days, setDays] = useState<7 | 30>(7);
  const { data, error, isPending } = useQuery(moderationStatsQuery(days));

  return (
    <details className="stats">
      <summary>{t.moderation.stats}</summary>
      <div className="filter">
        <label htmlFor="days">{t.moderation.period}</label>
        <select
          id="days"
          value={days}
          onChange={({ target }) => setDays(target.value === '30' ? 30 : 7)}
        >
          <option value={7}>{t.moderation.days(7)}</option>
          <option value={30}>{t.moderation.days(30)}</option>
        </select>
      </div>
      {isPending && <p>{t.moderation.loadingStats}</p>}
      <div role="alert">{error && <p className="form-error">{errorMessage(error)(t)}</p>}</div>
      {data && (
        <div className="stats-tables">
          <Table
            title={t.moderation.automaticCheck}
            rows={[
              [t.moderation.allowedCount, data.allowed],
              [t.moderation.rejectedCount, data.rejected],
              [t.moderation.escalatedCount, data.escalated],
            ]}
          />
          <Table
            title={t.moderation.decisions}
            rows={[
              [t.moderation.confirmedCount, data.confirmed],
              [t.moderation.dismissedCount, data.dismissed],
            ]}
          />
          <Table
            title={t.moderation.reportDecisions}
            rows={[
              [t.moderation.reportsConfirmed, data.reports.confirmed],
              [t.moderation.reportsDismissed, data.reports.dismissed],
            ]}
          />
          <Table
            title={t.moderation.appealDecisions}
            rows={[
              [t.moderation.appealsApproved, data.appeals.approved],
              [t.moderation.appealsRejected, data.appeals.rejected],
            ]}
          />
          {data.categories.length > 0 && (
            <Table
              title={t.moderation.reasons}
              rows={data.categories.map((c) => [categoryLabel(t, c.category), c.checks])}
            />
          )}
        </div>
      )}
    </details>
  );
}

function Table({ title, rows }: { title: string; rows: [string, number][] }) {
  const t = useMessages();
  return (
    <table>
      <caption>{title}</caption>
      <tbody>
        {rows.map(([name, value]) => (
          <tr key={name}>
            <th scope="row">{name}</th>
            <td>{t.format.number(value)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
