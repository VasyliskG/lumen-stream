import { useState, type PointerEvent, type ReactNode } from 'react';
import type { DayViews, VideoStats } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { axisMarks, everyNth } from './axis.ts';

/** Noon exists on every date, while midnight can be skipped by the clocks. */
const atNoon = (date: string) => `${date}T12:00:00`;

const percent = (part: number) => `${part * 100}%`;

/** Views of every day as bars, with the same numbers in a table. */
export function DailyChart({ days }: { days: DayViews[] }) {
  const t = useMessages();
  const total = days.reduce((sum, day) => sum + day.views, 0);
  const most = Math.max(...days.map((day) => day.views));
  const marks = axisMarks(most);
  const top = marks.at(-1) ?? 1;
  const middle = (i: number) => (i + 0.5) / days.length;

  return (
    <section className="stats-section">
      <h2>{t.studio.stats.byDay}</h2>
      {total === 0 ? (
        <p>{t.studio.stats.noViews}</p>
      ) : (
        <Plot
          summary={t.studio.stats.byDaySummary(t.format.number(total), t.format.number(most))}
          names={[t.studio.stats.date, t.studio.stats.views]}
          yMarks={marks.map((mark) => ({ at: mark / top, text: t.format.number(mark) }))}
          xMarks={everyNth(days.length).map((i) => ({
            at: middle(i),
            text: t.format.day(atNoon(days[i]?.date ?? '')),
          }))}
          points={days.map((day, i) => ({
            at: middle(i),
            text: t.studio.stats.dayViews(
              t.format.date(atNoon(day.date)),
              t.format.number(day.views),
            ),
          }))}
        >
          <div className="chart-bars">
            {days.map((day) => (
              <span key={day.date} style={{ height: percent(day.views / top) }} />
            ))}
          </div>
        </Plot>
      )}
      <ChartTable
        caption={t.studio.stats.byDay}
        head={[t.studio.stats.date, t.studio.stats.views]}
        rows={days.map((day) => [t.format.date(atNoon(day.date)), t.format.number(day.views)])}
      />
    </section>
  );
}

/** The share of views that reached each moment, as a line and as a table. */
export function RetentionChart({ points }: { points: NonNullable<VideoStats['retention']> }) {
  const t = useMessages();
  const last = points.at(-1);
  if (!last) return null;
  const line = points
    .map((p) => `${(p.positionMs / last.positionMs) * 100},${100 - p.share * 100}`)
    .join(' ');

  return (
    <div>
      <Plot
        summary={t.studio.stats.retentionSummary(t.format.percent(last.share))}
        names={[t.studio.stats.moment, t.studio.stats.reached]}
        yMarks={[0, 0.5, 1].map((at) => ({ at, text: t.format.percent(at) }))}
        xMarks={[0, 0.25, 0.5, 0.75, 1].map((at) => ({
          at,
          text: t.format.duration(at * last.positionMs),
        }))}
        points={points.map((p) => ({
          at: p.positionMs / last.positionMs,
          text: t.studio.stats.dayViews(t.format.duration(p.positionMs), t.format.percent(p.share)),
        }))}
      >
        <svg viewBox="0 0 100 100" preserveAspectRatio="none">
          <polygon className="chart-area" points={`0,100 ${line} 100,100`} />
          <polyline className="chart-line" points={line} />
        </svg>
      </Plot>
      <ChartTable
        caption={t.studio.stats.retention}
        head={[t.studio.stats.moment, t.studio.stats.reached]}
        rows={points.map((p) => [t.format.duration(p.positionMs), t.format.percent(p.share)])}
      />
    </div>
  );
}

/** A place on an axis, from 0 to 1, and what is written there. */
type Mark = { at: number; text: string };

type PlotProps = {
  summary: string;
  /** What the horizontal and the vertical axis show. */
  names: [x: string, y: string];
  xMarks: Mark[];
  yMarks: Mark[];
  /** The values under the pointer. */
  points: Mark[];
  children: ReactNode;
};

/** The frame of a chart: the axes and the value under the pointer. */
function Plot({ summary, names, xMarks, yMarks, points, children }: PlotProps) {
  const [active, setActive] = useState<Mark>();

  function point({ currentTarget, clientX }: PointerEvent<HTMLElement>) {
    const { left, width } = currentTarget.getBoundingClientRect();
    const at = (clientX - left) / width;
    const distance = (mark: Mark) => Math.abs(mark.at - at);
    setActive(points.reduce((best, next) => (distance(next) < distance(best) ? next : best)));
  }

  return (
    <figure className="chart">
      <div className="chart-name" aria-hidden="true">
        {names[1]}
      </div>
      <div
        className="chart-plot"
        role="img"
        aria-label={summary}
        onPointerDown={point}
        onPointerMove={point}
        onPointerLeave={() => setActive(undefined)}
      >
        {yMarks.map(({ at, text }) => (
          <span key={at} className="chart-y" style={{ bottom: percent(at) }}>
            <span>{text}</span>
          </span>
        ))}
        {children}
        {active && (
          <>
            <span className="chart-cursor" style={{ left: percent(active.at) }} />
            <span
              className="chart-tip"
              style={{ left: percent(active.at), translate: percent(-active.at) }}
            >
              {active.text}
            </span>
          </>
        )}
      </div>
      <div className="chart-x" aria-hidden="true">
        {xMarks.map(({ at, text }) => (
          <span key={at} style={{ left: `clamp(1.25rem, ${percent(at)}, calc(100% - 1.25rem))` }}>
            {text}
          </span>
        ))}
      </div>
      <div className="chart-name chart-name-x" aria-hidden="true">
        {names[0]}
      </div>
    </figure>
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
