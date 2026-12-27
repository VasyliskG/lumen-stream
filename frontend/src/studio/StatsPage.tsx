import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router';
import { channelStatsQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { EmptyState } from '../ui/EmptyState.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { PageHead } from '../ui/PageHead.tsx';
import { pageTitle } from '../ui/title.ts';
import { DailyChart } from './Charts.tsx';
import { usePeriod } from './period.ts';
import { HowCounted, PeriodSelect, Totals } from './StatsParts.tsx';
import { StudioTabs } from './StudioTabs.tsx';

/** How all videos of the author are watched. */
export function StatsPage() {
  const t = useMessages();
  const [days] = usePeriod();
  const { data, error, isPending } = useQuery(channelStatsQuery(days));
  // A channel can get subscribers before the first view.
  const isEmpty = data?.viewCount === 0 && data.current.newSubscribers === 0;

  return (
    <main className="page page-wide">
      <title>{pageTitle(t.studio.stats.title)}</title>
      <PageHead
        title={t.studio.stats.title}
        actions={!isEmpty && <PeriodSelect />}
        tabs={<StudioTabs />}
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
                name: t.studio.stats.newSubscribers,
                now: data.current.newSubscribers,
                before: data.previous.newSubscribers,
              },
            ]}
          />
          <DailyChart days={data.daily} />
          {data.topVideos.length > 0 && (
            <section className="stats-section">
              <h2>{t.studio.stats.topVideos}</h2>
              <ol className="top-videos">
                {data.topVideos.map((video) => (
                  <li key={video.id}>
                    <Link to={`/studio/videos/${video.id}/stats?days=${days}`}>{video.title}</Link>{' '}
                    <span className="video-date">{t.common.views(video.views)}</span>
                  </li>
                ))}
              </ol>
            </section>
          )}
          <HowCounted allTime={t.studio.stats.allTimeChannel(t.common.views(data.viewCount))}>
            <li>{t.studio.stats.subscriberRule}</li>
          </HowCounted>
        </>
      )}
    </main>
  );
}
