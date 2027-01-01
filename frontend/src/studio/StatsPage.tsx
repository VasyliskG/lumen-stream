import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router';
import type { ChannelStats } from '../api/client.ts';
import { channelStatsQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { EmptyState } from '../ui/EmptyState.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { PageHead } from '../ui/PageHead.tsx';
import { pageTitle } from '../ui/title.ts';
import { DailyChart, SourcesChart, TimeCharts } from './Charts.tsx';
import { periodSearch, usePeriod } from './period.ts';
import { HowCounted, PeriodSelect, Section, Totals } from './StatsParts.tsx';
import { StudioTabs } from './StudioTabs.tsx';
import { FormatsTable, VideosTable } from './VideosTable.tsx';

/** How all videos of the author are watched. */
export function StatsPage() {
  const t = useMessages();
  const [period] = usePeriod();
  const { data, error, isPending } = useQuery(channelStatsQuery(period));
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
              {
                name: t.studio.stats.views,
                about: t.studio.stats.about.views,
                now: data.current.views,
                before: data.previous?.views,
              },
              {
                name: t.studio.stats.viewers,
                about: t.studio.stats.about.viewers,
                now: data.current.viewers,
                before: data.previous?.viewers,
              },
              {
                name: t.studio.stats.watched,
                about: t.studio.stats.about.watched,
                now: data.current.watchedMinutes,
                before: data.previous?.watchedMinutes,
              },
              {
                name: t.studio.stats.newSubscribers,
                about: t.studio.stats.about.newSubscribers,
                now: data.current.newSubscribers,
                before: data.previous?.newSubscribers,
              },
            ]}
          />
          <DailyChart days={data.daily} />
          <SourcesChart sources={data.sources} />
          <Audience stats={data} />
          <Subscribers changes={data.subscribers} />
          <TimeCharts weekdays={data.weekdays} hours={data.hours} />
          <FormatsTable formats={data.formats} />
          {data.topVideos.length > 0 && (
            <section className="stats-section">
              <h2>{t.studio.stats.topVideos}</h2>
              <ol className="top-videos">
                {data.topVideos.map((video) => (
                  <li key={video.id}>
                    <Link to={`/studio/videos/${video.id}/stats?${periodSearch(period)}`}>
                      {video.title}
                    </Link>{' '}
                    <span className="video-date">{t.common.views(video.views)}</span>
                  </li>
                ))}
              </ol>
            </section>
          )}
          {data.videos.length > 0 && <VideosTable videos={data.videos} />}
          <HowCounted allTime={t.studio.stats.allTimeChannel(t.common.views(data.viewCount))}>
            <li>{t.studio.stats.subscriberRule}</li>
            <li>{t.studio.stats.sourceRule}</li>
          </HowCounted>
        </>
      )}
    </main>
  );
}

/** Who watches, as numbers that tell about nobody alone. */
function Audience({ stats }: { stats: ChannelStats }) {
  const t = useMessages();
  const { newViewers, returningViewers, subscriberShare } = stats.audience;
  const { about } = t.studio.stats;
  return (
    <Section title={t.studio.stats.audience} about={t.studio.stats.audienceAbout}>
      <Totals
        items={[
          // For all time everybody is new.
          ...(stats.previous
            ? [
                { name: t.studio.stats.newViewers, about: about.newViewers, now: newViewers },
                {
                  name: t.studio.stats.returningViewers,
                  about: about.returningViewers,
                  now: returningViewers,
                },
              ]
            : []),
          {
            name: t.studio.stats.subscriberShare,
            about: about.subscriberShare,
            now: subscriberShare,
            isShare: true,
          },
        ]}
      />
    </Section>
  );
}

function Subscribers({ changes }: { changes: ChannelStats['subscribers'] }) {
  const t = useMessages();
  const { joined, left, leftCountedFrom } = changes;
  const { about } = t.studio.stats;
  const note = left === null ? t.studio.stats.leftUnknown : undefined;
  return (
    <Section title={t.studio.stats.subscribers} about={t.studio.stats.subscribersAbout}>
      {leftCountedFrom && (
        <p className="notice">{t.studio.stats.leftFrom(t.format.date(leftCountedFrom))}</p>
      )}
      <Totals
        items={[
          { name: t.studio.stats.joined, about: about.joined, now: joined },
          { name: t.studio.stats.left, about: about.left, now: left, note },
          {
            name: t.studio.stats.net,
            about: about.net,
            now: left === null ? null : joined - left,
            note,
          },
        ]}
      />
    </Section>
  );
}
