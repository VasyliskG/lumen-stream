import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { moderationStatsQuery } from '../api/queries.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { categoryLabel } from './findings.ts';

/** How the automatic check works and how often moderators agree with it. */
export function Stats() {
  const [days, setDays] = useState<7 | 30>(7);
  const { data, error, isPending } = useQuery(moderationStatsQuery(days));

  return (
    <details className="stats">
      <summary>Статистика</summary>
      <div className="filter">
        <label htmlFor="days">Період</label>
        <select
          id="days"
          value={days}
          onChange={({ target }) => setDays(target.value === '30' ? 30 : 7)}
        >
          <option value={7}>7 днів</option>
          <option value={30}>30 днів</option>
        </select>
      </div>
      {isPending && <p>Завантажуємо статистику…</p>}
      <div role="alert">{error && <p className="form-error">{errorMessage(error)}</p>}</div>
      {data && (
        <div className="stats-tables">
          <Table
            title="Автоматична перевірка"
            rows={[
              ['Дозволено', data.allowed],
              ['Відхилено', data.rejected],
              ['Передано модератору', data.escalated],
            ]}
          />
          <Table
            title="Рішення модераторів"
            rows={[
              ['Підозра підтвердилася, відхилено', data.confirmed],
              ['Підозра не підтвердилася, опубліковано', data.dismissed],
            ]}
          />
          {data.categories.length > 0 && (
            <Table
              title="Причини"
              rows={data.categories.map((c) => [categoryLabel(c.category), c.checks])}
            />
          )}
        </div>
      )}
    </details>
  );
}

function Table({ title, rows }: { title: string; rows: [string, number][] }) {
  return (
    <table>
      <caption>{title}</caption>
      <tbody>
        {rows.map(([name, value]) => (
          <tr key={name}>
            <th scope="row">{name}</th>
            <td>{value}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
