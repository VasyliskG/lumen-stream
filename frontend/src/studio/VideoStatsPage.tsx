import { useQuery } from '@tanstack/react-query';
import { useParams } from 'react-router';
import { ApiError, type VideoStats } from '../api/client.ts';
import { studioVideoQuery, videoStatsQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { NotFoundPage } from '../pages/ErrorPage.tsx';
import { EmptyState } from '../ui/EmptyState.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { Thumbnail } from '../ui/Thumbnail.tsx';
import { pageTitle } from '../ui/title.ts';
import { DailyChart, RetentionChart } from './Charts.tsx';
import { usePeriod } from './period.ts';
import { CsvButton, HowCounted, PeriodSelect, Section, Totals } from './StatsParts.tsx';
import { VideoHead } from './VideoHead.tsx';

/** How one video is watched and where viewers leave it. */
export function VideoStatsPage() {
  const t = useMessages();
  const { videoId = '' } = useParams();
  const [period] = usePeriod();
  const { data, error, isPending } = useQuery(videoStatsQuery(videoId, period));
  // Only for the picture beside the curve, so the page does not wait for it.
  const { data: video } = useQuery(studioVideoQuery(videoId));

  if (error instanceof ApiError && error.status === 404) return <NotFoundPage />;
  const title = data ? t.studio.stats.ofVideo(data.title) : t.studio.stats.title;
  // Likes and comments do not need a view.
  const isEmpty = data?.viewCount === 0 && data.current.likes === 0 && data.current.comments === 0;
  const { about } = t.studio.stats;
  return (
    <main className="page page-wide">
      <title>{pageTitle(title)}</title>
      <VideoHead
        videoId={videoId}
        title={data?.title ?? t.common.video}
        hasStats
        actions={!isEmpty && <PeriodSelect />}
      />
      {isPending && <p role="status">{t.studio.stats.loading}</p>}
      <div role="alert">{error && <p className="form-error">{errorMessage(error)(t)}</p>}</div>
      {isEmpty && <EmptyState icon="video">{t.studio.stats.empty}</EmptyState>}
      {data && !isEmpty && (
        <>
          <Totals
            items={[
              {
                name: t.studio.stats.views,
                about: about.views,
                now: data.current.views,
                before: data.previous?.views,
              },
              {
                name: t.studio.stats.viewers,
                about: about.viewers,
                now: data.current.viewers,
                before: data.previous?.viewers,
              },
              {
                name: t.studio.stats.watched,
                about: about.watched,
                now: data.current.watchedMinutes,
                before: data.previous?.watchedMinutes,
              },
              {
                name: t.studio.stats.averageShare,
                about: about.averageShare,
                now: data.current.averageShare,
                before: data.previous?.averageShare,
                isShare: true,
              },
              {
                name: t.studio.stats.likes,
                about: about.likes,
                now: data.current.likes,
                before: data.previous?.likes,
              },
              {
                name: t.studio.stats.comments,
                about: about.comments,
                now: data.current.comments,
                before: data.previous?.comments,
              },
            ]}
          />
          <FirstViews day={data.firstDay} week={data.firstWeek} />
          <DailyChart days={data.daily} />
          <section className="stats-section">
            <h2>{t.studio.stats.retention}</h2>
            {data.retention ? (
              <>
                <p className="stats-about">{t.studio.stats.retentionLead}</p>
                <div className="retention">
                  {video && <Thumbnail video={video} />}
                  <RetentionChart videoId={videoId} points={data.retention} />
                </div>
              </>
            ) : (
              <p>{t.studio.stats.retentionFew}</p>
            )}
          </section>
          <SearchQueries queries={data.searchQueries} />
          <HowCounted allTime={t.studio.stats.allTimeVideo(t.common.views(data.viewCount))}>
            {data.retention &&
              t.studio.stats.retentionRules.map((rule) => <li key={rule}>{rule}</li>)}
          </HowCounted>
        </>
      )}
    </main>
  );
}

/** The start of a video beside the usual start of the videos before it. */
function FirstViews({ day, week }: { day: VideoStats['firstDay']; week: VideoStats['firstWeek'] }) {
  const t = useMessages();
  if (!day || !week) return null;
  const card = (name: string, about: string, start: NonNullable<VideoStats['firstDay']>) => ({
    name,
    about,
    now: start.views,
    before: start.usualViews,
    note: [
      start.usualViews === null
        ? t.studio.stats.nothingBefore
        : t.studio.stats.usually(
            t.format.number(Math.round(start.usualViews * 10) / 10),
            start.comparedVideos,
          ),
      ...(start.isOver ? [] : [t.studio.stats.stillRunning]),
    ].join(' · '),
  });
  return (
    <Section title={t.studio.stats.firstViews} about={t.studio.stats.firstViewsAbout}>
      <Totals
        items={[
          card(t.studio.stats.firstDay, t.studio.stats.about.firstDay, day),
          card(t.studio.stats.firstWeek, t.studio.stats.about.firstWeek, week),
        ]}
      />
    </Section>
  );
}

/** What people typed in the search before they opened the video. */
function SearchQueries({ queries }: { queries: VideoStats['searchQueries'] }) {
  const t = useMessages();
  const title = t.studio.stats.searches;
  const head = [t.studio.stats.query, t.studio.stats.views];
  return (
    <Section title={title} about={t.studio.stats.searchesAbout}>
      {queries.length === 0 ? (
        <p>{t.studio.stats.noSearches}</p>
      ) : (
        <>
          <table className="bar-table">
            <caption className="visually-hidden">{title}</caption>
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
              {queries.map(({ query, views }) => (
                <tr key={query}>
                  <th scope="row">{query}</th>
                  <td>{t.format.number(views)}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <CsvButton
            name={title}
            rows={[head, ...queries.map(({ query, views }) => [query, views])]}
          />
        </>
      )}
    </Section>
  );
}
