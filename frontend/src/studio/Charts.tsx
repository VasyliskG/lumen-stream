import { useState, type MouseEvent, type PointerEvent, type ReactNode } from 'react';
import { Link, useNavigate } from 'react-router';
import type { ChannelStats, DayViews, VideoStats } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { watchUrl } from '../watch/watchUrl.ts';
import { axisMarks, everyNth } from './axis.ts';
import type { CsvValue } from './csv.ts';
import { groupDays } from './period.ts';
import { CsvButton, Section } from './StatsParts.tsx';

/** Noon exists on every date, while midnight can be skipped by the clocks. */
const atNoon = (date: string) => `${date}T12:00:00`;

const percent = (part: number) => `${part * 100}%`;

/** Views of every day, or of every week or month of a long period. */
export function DailyChart({ days }: { days: DayViews[] }) {
  const t = useMessages();
  const { step, bars } = groupDays(days);
  const name = (from: string, to: string) =>
    from === to
      ? t.format.date(atNoon(from))
      : `${t.format.date(atNoon(from))} – ${t.format.date(atNoon(to))}`;
  return (
    <BarChart
      title={t.studio.stats.byStep[step]}
      about={t.studio.stats.byDayAbout}
      axis={t.studio.stats.date}
      bars={bars.map(({ from, to, views }) => ({
        name: name(from, to),
        short: t.format.day(atNoon(from)),
        views,
      }))}
      // The days themselves, whatever the chart shows.
      csv={days.map(({ date, views }) => [date, views])}
    />
  );
}

/** On which days and at what time people watch. */
export function TimeCharts({ weekdays, hours }: Pick<ChannelStats, 'weekdays' | 'hours'>) {
  const t = useMessages();
  return (
    <div className="stats-pair">
      <BarChart
        title={t.studio.stats.byWeekday}
        about={t.studio.stats.byWeekdayAbout}
        axis={t.studio.stats.weekday}
        bars={weekdays.map((views, i) => ({
          name: t.format.weekday(i, 'long'),
          short: t.format.weekday(i, 'short'),
          views,
        }))}
        areAllNamed
      />
      <BarChart
        title={t.studio.stats.byHour}
        about={t.studio.stats.byHourAbout}
        axis={t.studio.stats.hour}
        bars={hours.map((views, i) => ({ name: t.format.hour(i), short: t.format.hour(i), views }))}
      />
    </div>
  );
}

/** null is a group that is too small to be shown. */
type Bar = { name: string; short: string; views: number | null };

type BarChartProps = {
  title: string;
  about: string;
  /** What the bars are. */
  axis: string;
  bars: Bar[];
  /** Every bar has room for its name. */
  areAllNamed?: boolean;
  csv?: CsvValue[][];
};

/** Bars, with the same numbers in a table. */
function BarChart({ title, about, axis, bars, areAllNamed, csv }: BarChartProps) {
  const t = useMessages();
  const total = bars.reduce((sum, { views }) => sum + (views ?? 0), 0);
  const most = Math.max(...bars.map(({ views }) => views ?? 0));
  const marks = axisMarks(most);
  const top = marks.at(-1) ?? 1;
  const middle = (i: number) => (i + 0.5) / bars.length;
  const named = areAllNamed ? bars.map((_, i) => i) : everyNth(bars.length);
  const show = (views: number | null) =>
    views === null ? t.studio.stats.fewInGroup : t.format.number(views);
  const isHidden = bars.some(({ views }) => views === null);

  return (
    <Section title={title} about={about}>
      {total === 0 ? (
        <p>{isHidden ? t.studio.stats.allFew : t.studio.stats.noViews}</p>
      ) : (
        <Plot
          summary={t.studio.stats.barsSummary(title, t.format.number(total), t.format.number(most))}
          names={[axis, t.studio.stats.views]}
          yMarks={marks.map((mark) => ({ at: mark / top, text: t.format.number(mark) }))}
          xMarks={named.map((i) => ({ at: middle(i), text: bars[i]?.short ?? '' }))}
          points={bars.map(({ name, views }, i) => ({
            at: middle(i),
            text: t.studio.stats.dayViews(name, show(views)),
          }))}
        >
          <div className="chart-bars">
            {bars.map(({ name, views }) => (
              <span
                key={name}
                className={views === null ? 'chart-few' : undefined}
                style={views === null ? undefined : { height: percent(views / top) }}
              />
            ))}
          </div>
        </Plot>
      )}
      {total > 0 && isHidden && <p className="stats-about">{t.studio.stats.fewMark}</p>}
      <ChartTable
        caption={title}
        head={[axis, t.studio.stats.views]}
        rows={bars.map(({ name, views }) => [name, show(views)])}
        csv={csv ?? bars.map(({ name, views }) => [name, views])}
      />
    </Section>
  );
}

/** From where the viewers came: a table whose numbers are also bars. */
export function SourcesChart({ sources }: Pick<ChannelStats, 'sources'>) {
  const t = useMessages();
  // The server hides the order of the small groups too, so they stay at the end.
  const sorted = [...sources].sort((a, b) => (b.views ?? -1) - (a.views ?? -1));
  const most = Math.max(1, ...sources.map(({ views }) => views ?? 0));
  const title = t.studio.stats.sources;
  return (
    <Section title={title} about={t.studio.stats.sourcesAbout}>
      {sources.length === 0 ? (
        <p>{t.studio.stats.noViews}</p>
      ) : (
        <>
          <table className="bar-table">
            <caption className="visually-hidden">{title}</caption>
            <thead className="visually-hidden">
              <tr>
                <th scope="col">{t.studio.stats.source}</th>
                <th scope="col">{t.studio.stats.views}</th>
              </tr>
            </thead>
            <tbody>
              {sorted.map(({ source, views }) => (
                <tr key={source}>
                  <th scope="row">{t.studio.stats.sourceNames[source]}</th>
                  <td>
                    {views === null ? (
                      <span className="stats-about">{t.studio.stats.fewInGroup}</span>
                    ) : (
                      <>
                        <span className="bar" style={{ width: percent(views / most) }} />
                        <span>{t.format.number(views)}</span>
                      </>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          <CsvButton
            name={title}
            rows={[
              [t.studio.stats.source, t.studio.stats.views],
              ...sorted.map(({ source, views }) => [t.studio.stats.sourceNames[source], views]),
            ]}
          />
        </>
      )}
    </Section>
  );
}

type RetentionProps = { videoId: string; points: NonNullable<VideoStats['retention']> };

/** The share of views that reached each moment, as a line and as a table. */
export function RetentionChart({ videoId, points }: RetentionProps) {
  const t = useMessages();
  const navigate = useNavigate();
  const last = points.at(-1);
  if (!last) return null;
  const at = (positionMs: number) => positionMs / last.positionMs;
  const lineOf = (shares: number[]) =>
    shares
      .map((share, i) => `${at(points[i]?.positionMs ?? 0) * 100},${100 - share * 100}`)
      .join(' ');
  const line = lineOf(points.map(({ share }) => share));
  const channel = points.flatMap(({ channelShare }) => channelShare ?? []);
  const hasChannel = channel.length === points.length;
  const open = (positionMs: number) => watchUrl(videoId, undefined, positionMs);
  const { moment, reached, channelAverage } = t.studio.stats;
  const head = [moment, reached, ...(hasChannel ? [channelAverage] : [])];

  return (
    <div>
      {hasChannel && (
        <ul className="chart-legend">
          <li>{t.studio.stats.thisVideo}</li>
          <li className="chart-legend-channel">{channelAverage}</li>
        </ul>
      )}
      <Plot
        summary={t.studio.stats.retentionSummary(t.format.percent(last.share))}
        names={[moment, reached]}
        yMarks={[0, 0.5, 1].map((at) => ({ at, text: t.format.percent(at) }))}
        xMarks={[0, 0.25, 0.5, 0.75, 1].map((at) => ({
          at,
          text: t.format.duration(at * last.positionMs),
        }))}
        points={points.map((p) => ({
          at: at(p.positionMs),
          text: t.studio.stats.dayViews(
            t.format.duration(p.positionMs),
            t.format.percent(p.share) +
              (p.channelShare === null
                ? ''
                : ` · ${t.studio.stats.channelHas(t.format.percent(p.channelShare))}`),
          ),
        }))}
        onPick={(i) => void navigate(open(points[i]?.positionMs ?? 0))}
      >
        <svg viewBox="0 0 100 100" preserveAspectRatio="none">
          <polygon className="chart-area" points={`0,100 ${line} 100,100`} />
          {hasChannel && <polyline className="chart-line-channel" points={lineOf(channel)} />}
          <polyline className="chart-line" points={line} />
        </svg>
      </Plot>
      <ChartTable
        caption={t.studio.stats.retention}
        head={head}
        rows={points.map((p) => [
          <Link key="moment" to={open(p.positionMs)}>
            {t.format.duration(p.positionMs)}
          </Link>,
          t.format.percent(p.share),
          ...(hasChannel ? [t.format.percent(p.channelShare ?? 0)] : []),
        ])}
        csv={points.map((p) => [
          t.format.duration(p.positionMs),
          p.share,
          ...(hasChannel ? [p.channelShare] : []),
        ])}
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
  /** A click chooses the nearest point. The table has links for the keyboard. */
  onPick?: (index: number) => void;
  children: ReactNode;
};

/** The frame of a chart: the axes and the value under the pointer. */
function Plot({ summary, names, xMarks, yMarks, points, onPick, children }: PlotProps) {
  const [active, setActive] = useState<Mark>();

  function nearest({ currentTarget, clientX }: MouseEvent<HTMLElement>): Mark {
    const { left, width } = currentTarget.getBoundingClientRect();
    const at = (clientX - left) / width;
    const distance = (mark: Mark) => Math.abs(mark.at - at);
    return points.reduce((best, next) => (distance(next) < distance(best) ? next : best));
  }
  const point = (event: PointerEvent<HTMLElement>) => setActive(nearest(event));

  return (
    <figure className="chart">
      <div className="chart-name" aria-hidden="true">
        {names[1]}
      </div>
      {/* The keyboard has the same links in the table. */}
      {/* eslint-disable-next-line jsx-a11y-x/click-events-have-key-events, jsx-a11y-x/no-noninteractive-element-interactions */}
      <div
        className={onPick ? 'chart-plot chart-open' : 'chart-plot'}
        role="img"
        aria-label={summary}
        onPointerDown={point}
        onPointerMove={point}
        onPointerLeave={() => setActive(undefined)}
        onClick={onPick && ((event) => onPick(points.indexOf(nearest(event))))}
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

type TableProps = {
  caption: string;
  head: string[];
  /** The first cell names the row. */
  rows: ReactNode[][];
  /** The same rows without the formats of the language. */
  csv: CsvValue[][];
};

function ChartTable({ caption, head, rows, csv }: TableProps) {
  const t = useMessages();
  return (
    <details className="stats">
      <summary>{t.studio.stats.asTable}</summary>
      <CsvButton name={caption} rows={[head, ...csv]} />
      <table className="chart-table">
        <caption className="visually-hidden">{caption}</caption>
        <thead>
          <tr>
            {head.map((name) => (
              <th key={name} scope="col">
                {name}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map(([name, ...values], i) => (
            <tr key={i}>
              <th scope="row">{name}</th>
              {values.map((value, column) => (
                <td key={column}>{value}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </details>
  );
}
