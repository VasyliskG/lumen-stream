import type { DayViews, VideoStats } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';

/** Noon exists on every date, while midnight can be skipped by the clocks. */
const atNoon = (date: string) => `${date}T12:00:00`;

const column = 10;
const gap = 2;
const height = 100;

/** Views of every day as bars, with the same numbers in a table. */
export function DailyChart({ days }: { days: DayViews[] }) {
  const t = useMessages();
  const total = days.reduce((sum, day) => sum + day.views, 0);
  const most = Math.max(...days.map((day) => day.views));
  const first = days[0];
  const last = days.at(-1);

  return (
    <section className="stats-section">
      <h2>{t.studio.stats.byDay}</h2>
      {total === 0 ? (
        <p>{t.studio.stats.noViews}</p>
      ) : (
        <figure className="chart">
          <span className="chart-top">{t.format.number(most)}</span>
          <svg
            role="img"
            aria-label={t.studio.stats.byDaySummary(t.format.number(total), t.format.number(most))}
            viewBox={`0 0 ${days.length * column} ${height}`}
            preserveAspectRatio="none"
          >
            {days.map((day, i) => {
              const size = (day.views / most) * height;
              return (
                <g key={day.date}>
                  <title>
                    {t.studio.stats.dayViews(
                      t.format.date(atNoon(day.date)),
                      t.format.number(day.views),
                    )}
                  </title>
                  <rect className="chart-hit" x={i * column} width={column} height={height} />
                  <rect
                    className="chart-bar"
                    x={i * column + gap / 2}
                    y={height - size}
                    width={column - gap}
                    height={size}
                  />
                </g>
              );
            })}
          </svg>
          <figcaption className="chart-ends">
            <span>{first && t.format.date(atNoon(first.date))}</span>
            <span>{last && t.format.date(atNoon(last.date))}</span>
          </figcaption>
        </figure>
      )}
      <ChartTable
        caption={t.studio.stats.byDay}
        head={[t.studio.stats.date, t.studio.stats.views]}
        rows={days.map((day) => [t.format.date(atNoon(day.date)), t.format.number(day.views)])}
      />
    </section>
  );
}

const curveWidth = 1000;

/** The share of views that reached each moment, as a line and as a table. */
export function RetentionChart({ points }: { points: NonNullable<VideoStats['retention']> }) {
  const t = useMessages();
  const last = points.at(-1);
  if (!last) return null;
  const x = (positionMs: number) => (positionMs / last.positionMs) * curveWidth;
  const line = points.map((p) => `${x(p.positionMs)},${height - p.share * height}`).join(' ');

  return (
    <>
      <figure className="chart">
        <span className="chart-top">{t.format.percent(1)}</span>
        <svg
          role="img"
          aria-label={t.studio.stats.retentionSummary(t.format.percent(last.share))}
          viewBox={`0 0 ${curveWidth} ${height}`}
          preserveAspectRatio="none"
        >
          <line className="chart-grid" x2={curveWidth} y1={height / 2} y2={height / 2} />
          <polygon className="chart-area" points={`0,${height} ${line} ${curveWidth},${height}`} />
          <polyline className="chart-line" points={line} />
          {points.map((point, i) => {
            const from = x(((points[i - 1] ?? point).positionMs + point.positionMs) / 2);
            const to = x(((points[i + 1] ?? point).positionMs + point.positionMs) / 2);
            return (
              <rect
                key={point.positionMs}
                className="chart-hit"
                x={from}
                width={to - from}
                height={height}
              >
                <title>
                  {t.studio.stats.dayViews(
                    t.format.duration(point.positionMs),
                    t.format.percent(point.share),
                  )}
                </title>
              </rect>
            );
          })}
        </svg>
        <figcaption className="chart-ends">
          <span>{t.format.duration(0)}</span>
          <span>{t.format.duration(last.positionMs)}</span>
        </figcaption>
      </figure>
      <ChartTable
        caption={t.studio.stats.retention}
        head={[t.studio.stats.moment, t.studio.stats.reached]}
        rows={points.map((p) => [t.format.duration(p.positionMs), t.format.percent(p.share)])}
      />
    </>
  );
}

type Row = [name: string, value: string];

function ChartTable({ caption, head, rows }: { caption: string; head: Row; rows: Row[] }) {
  const t = useMessages();
  return (
    <details className="stats">
      <summary>{t.studio.stats.asTable}</summary>
      <table className="chart-table">
        <caption className="visually-hidden">{caption}</caption>
        <thead>
          <tr>
            <th scope="col">{head[0]}</th>
            <th scope="col">{head[1]}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map(([name, value]) => (
            <tr key={name}>
              <th scope="row">{name}</th>
              <td>{value}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </details>
  );
}
