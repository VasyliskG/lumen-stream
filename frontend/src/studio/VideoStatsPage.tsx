import { useQuery } from '@tanstack/react-query';
import { useParams } from 'react-router';
import { ApiError } from '../api/client.ts';
import { studioVideoQuery, videoStatsQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { NotFoundPage } from '../pages/ErrorPage.tsx';
import { EmptyState } from '../ui/EmptyState.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { Thumbnail } from '../ui/Thumbnail.tsx';
import { pageTitle } from '../ui/title.ts';
import { DailyChart, RetentionChart } from './Charts.tsx';
import { usePeriod } from './period.ts';
import { HowCounted, PeriodSelect, Totals } from './StatsParts.tsx';
import { VideoHead } from './VideoHead.tsx';

/** How one video is watched and where viewers leave it. */
export function VideoStatsPage() {
  const t = useMessages();
  const { videoId = '' } = useParams();
  const [days] = usePeriod();
  const { data, error, isPending } = useQuery(videoStatsQuery(videoId, days));
  // Only for the picture beside the curve, so the page does not wait for it.
  const { data: video } = useQuery(studioVideoQuery(videoId));

  if (error instanceof ApiError && error.status === 404) return <NotFoundPage />;
  const title = data ? t.studio.stats.ofVideo(data.title) : t.studio.stats.title;
  // Likes and comments do not need a view.
  const isEmpty = data?.viewCount === 0 && data.current.likes === 0 && data.current.comments === 0;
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
              { name: t.studio.stats.views, now: data.current.views, before: data.previous.views },
              {
                name: t.studio.stats.viewers,
                now: data.current.viewers,
                before: data.previous.viewers,
              },
              {
                name: t.studio.stats.watched,
                now: data.current.watchedMinutes,
                before: data.previous.watchedMinutes,
              },
              {
                name: t.studio.stats.averageShare,
                now: data.current.averageShare,
                before: data.previous.averageShare,
                isShare: true,
              },
              { name: t.studio.stats.likes, now: data.current.likes, before: data.previous.likes },
              {
                name: t.studio.stats.comments,
                now: data.current.comments,
                before: data.previous.comments,
              },
            ]}
          />
          <DailyChart days={data.daily} />
          <section className="stats-section">
            <h2>{t.studio.stats.retention}</h2>
            {data.retention ? (
              <>
                <p>{t.studio.stats.retentionLead}</p>
                <div className="retention">
                  {video && <Thumbnail video={video} />}
                  <RetentionChart points={data.retention} />
                </div>
              </>
            ) : (
              <p>{t.studio.stats.retentionFew}</p>
            )}
          </section>
          <HowCounted allTime={t.studio.stats.allTimeVideo(t.common.views(data.viewCount))}>
            {data.retention &&
              t.studio.stats.retentionRules.map((rule) => <li key={rule}>{rule}</li>)}
          </HowCounted>
        </>
      )}
    </main>
  );
}
