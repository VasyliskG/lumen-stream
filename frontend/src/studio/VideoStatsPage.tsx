import { useQuery } from '@tanstack/react-query';
import { Link, useParams } from 'react-router';
import { ApiError } from '../api/client.ts';
import { videoStatsQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { NotFoundPage } from '../pages/ErrorPage.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { pageTitle } from '../ui/title.ts';
import { DailyChart, RetentionChart } from './Charts.tsx';
import { usePeriod } from './period.ts';
import { HowCounted, PeriodSelect, Totals } from './StatsParts.tsx';

/** How one video is watched and where viewers leave it. */
export function VideoStatsPage() {
  const t = useMessages();
  const { videoId = '' } = useParams();
  const [days] = usePeriod();
  const { data, error, isPending } = useQuery(videoStatsQuery(videoId, days));

  if (error instanceof ApiError && error.status === 404) return <NotFoundPage />;
  const title = data ? t.studio.stats.ofVideo(data.title) : t.studio.stats.title;
  // Likes and comments do not need a view.
  const isEmpty = data?.viewCount === 0 && data.current.likes === 0 && data.current.comments === 0;
  return (
    <main className="page page-wide">
      <title>{pageTitle(title)}</title>
      <p className="page-actions">
        <Link to={`/studio/videos/${videoId}`}>{t.studio.stats.toVideo}</Link>
        <Link to={`/studio/stats?days=${days}`}>{t.studio.stats.ofChannel}</Link>
      </p>
      <h1 className="stats-title">{title}</h1>
      {!isEmpty && <PeriodSelect />}
      {isPending && <p role="status">{t.studio.stats.loading}</p>}
      <div role="alert">{error && <p className="form-error">{errorMessage(error)(t)}</p>}</div>
      {isEmpty && <p className="lead">{t.studio.stats.empty}</p>}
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
          <section className="stats-section">
            <h2>{t.studio.stats.retention}</h2>
            {data.retention ? (
              <>
                <p>{t.studio.stats.retentionLead}</p>
                <RetentionChart points={data.retention} />
                <ul className="stats-rules">
                  {t.studio.stats.retentionRules.map((rule) => (
                    <li key={rule}>{rule}</li>
                  ))}
                </ul>
              </>
            ) : (
              <p>{t.studio.stats.retentionFew}</p>
            )}
          </section>
          <DailyChart days={data.daily} />
          <HowCounted allTime={t.studio.stats.allTimeVideo(t.common.views(data.viewCount))} />
        </>
      )}
    </main>
  );
}
