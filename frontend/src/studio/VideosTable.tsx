import { useState } from 'react';
import { Link } from 'react-router';
import type { ChannelStats } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { Cell, DataTable } from '../ui/DataTable.tsx';
import { periodSearch, usePeriod } from './period.ts';
import { CsvButton, Section } from './StatsParts.tsx';

type Row = ChannelStats['videos'][number];

const pageSize = 20;

/** What the table can be sorted by. null is a hidden number. */
const values = {
  views: (row: Row) => row.views,
  averageTime: (row: Row) => row.watching?.averageWatchedMs ?? null,
  finished: (row: Row) => row.watching?.finishedShare ?? null,
  likes: (row: Row) => row.likes,
  comments: (row: Row) => row.comments,
  subscribed: (row: Row) => row.newSubscribers,
  published: (row: Row) => Date.parse(row.publishedAt),
};
type Key = keyof typeof values;
const keys = Object.keys(values) as Key[];

/** Spreadsheets count with seconds, and "1:05" would be an hour there. */
const seconds = (watching: Row['watching']) => watching && watching.averageWatchedMs / 1000;

/** Every video of the channel with the numbers of the period. */
export function VideosTable({ videos }: { videos: Row[] }) {
  const t = useMessages();
  const [period] = usePeriod();
  const [key, setKey] = useState<Key>('views');
  const [isAscending, setAscending] = useState(false);
  const [shown, setShown] = useState(pageSize);
  const names = t.studio.stats.videoColumns;
  const title = t.studio.stats.allVideos;

  const sorted = [...videos].sort((a, b) => {
    const [x, y] = [values[key](a), values[key](b)];
    // Hidden numbers are the last in both directions.
    if (x === null || y === null) return Number(x === null) - Number(y === null);
    return isAscending ? x - y : y - x;
  });
  const numbers = (value: number | null, format: (n: number) => string, { views }: Row) =>
    value !== null ? format(value) : views === 0 ? '—' : t.studio.stats.few;

  return (
    <Section title={title} about={t.studio.stats.allVideosAbout}>
      <div className="stats-tools">
        <div className="filter">
          <label htmlFor="videos-sort">{t.studio.stats.sort}</label>
          <select
            id="videos-sort"
            value={key}
            onChange={({ target }) => setKey(keys.find((key) => key === target.value) ?? 'views')}
          >
            {keys.map((key) => (
              <option key={key} value={key}>
                {names[key]}
              </option>
            ))}
          </select>
        </div>
        <button
          type="button"
          className="button button-quiet"
          onClick={() => setAscending(!isAscending)}
        >
          {isAscending ? t.studio.stats.ascending : t.studio.stats.descending}
        </button>
        <CsvButton
          name={title}
          rows={[
            [
              t.common.video,
              ...keys.map((key) =>
                key === 'averageTime' ? t.studio.stats.inSeconds(names[key]) : names[key],
              ),
            ],
            ...sorted.map((row) => [
              row.title,
              ...keys.map((key) => {
                if (key === 'published') return row.publishedAt;
                return key === 'averageTime' ? seconds(row.watching) : values[key](row);
              }),
            ]),
          ]}
        />
      </div>
      <DataTable label={title} columns={[t.common.video, ...keys.map((key) => names[key])]}>
        {sorted.slice(0, shown).map((row) => (
          <tr key={row.id}>
            <Cell column={t.common.video} isMain>
              <Link to={`/studio/videos/${row.id}/stats?${periodSearch(period)}`}>{row.title}</Link>
              {row.isShort && <span className="cell-note">{t.studio.stats.short}</span>}
            </Cell>
            <Cell column={names.views}>{t.format.number(row.views)}</Cell>
            <Cell column={names.averageTime}>
              {numbers(values.averageTime(row), t.format.duration, row)}
            </Cell>
            <Cell column={names.finished}>
              {numbers(values.finished(row), t.format.percent, row)}
            </Cell>
            <Cell column={names.likes}>{t.format.number(row.likes)}</Cell>
            <Cell column={names.comments}>{t.format.number(row.comments)}</Cell>
            <Cell column={names.subscribed}>
              {numbers(row.newSubscribers, t.format.number, row)}
            </Cell>
            <Cell column={names.published}>{t.format.date(row.publishedAt)}</Cell>
          </tr>
        ))}
      </DataTable>
      {shown < sorted.length && (
        <button type="button" className="button" onClick={() => setShown(shown + pageSize)}>
          {t.common.showMore}
        </button>
      )}
    </Section>
  );
}

/** Ordinary and short videos are watched in different ways, so they stand apart. */
export function FormatsTable({ formats }: Pick<ChannelStats, 'formats'>) {
  const t = useMessages();
  const names = t.studio.stats.formatColumns;
  const rows = [
    { name: t.studio.stats.regular, ...formats.regular },
    { name: t.studio.stats.shorts, ...formats.short },
  ];
  const title = t.studio.stats.formats;
  return (
    <Section title={title} about={t.studio.stats.formatsAbout}>
      <DataTable label={title} columns={Object.values(names)}>
        {rows.map(({ name, views, watching }) => {
          const show = (format: (w: NonNullable<typeof watching>) => string) =>
            watching ? format(watching) : views === 0 ? '—' : t.studio.stats.few;
          return (
            <tr key={name}>
              <Cell column={names.format} isMain>
                {name}
              </Cell>
              <Cell column={names.views}>{t.format.number(views)}</Cell>
              <Cell column={names.minutes}>{show((w) => t.format.number(w.watchedMinutes))}</Cell>
              <Cell column={names.averageTime}>
                {show((w) => t.format.duration(w.averageWatchedMs))}
              </Cell>
              <Cell column={names.averageShare}>
                {show((w) => t.format.percent(w.averageShare))}
              </Cell>
              <Cell column={names.finished}>{show((w) => t.format.percent(w.finishedShare))}</Cell>
            </tr>
          );
        })}
      </DataTable>
      <CsvButton
        name={title}
        rows={[
          Object.values({ ...names, averageTime: t.studio.stats.inSeconds(names.averageTime) }),
          ...rows.map(({ name, views, watching }) => [
            name,
            views,
            watching?.watchedMinutes ?? null,
            seconds(watching),
            watching?.averageShare ?? null,
            watching?.finishedShare ?? null,
          ]),
        ]}
      />
    </Section>
  );
}
