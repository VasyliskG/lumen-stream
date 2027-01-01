import type { ReactNode } from 'react';
import { useInfiniteQuery, useQuery, type UseInfiniteQueryResult } from '@tanstack/react-query';
import { Link, useParams } from 'react-router';
import { ApiError, type VideoCard } from '../api/client.ts';
import { channelQuery, channelVideosQuery, meQuery } from '../api/queries.ts';
import { ChannelPosts } from '../community/ChannelPosts.tsx';
import { useMessages } from '../i18n/context.ts';
import { NotFoundPage } from '../pages/ErrorPage.tsx';
import { ShortCard } from '../shorts/ShortCard.tsx';
import { SubscribeButton } from '../social/SubscribeButton.tsx';
import { Avatar } from '../ui/Avatar.tsx';
import { EmptyState } from '../ui/EmptyState.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { NameStatus } from '../ui/NameStatus.tsx';
import { Tabs } from '../ui/Tabs.tsx';
import { pageTitle } from '../ui/title.ts';
import { from } from '../watch/origin.ts';
import { VideoGrid } from './VideoGrid.tsx';

/** The public page of an author: ordinary videos, short ones or posts. */
export function ChannelVideosPage({ format }: { format: 'regular' | 'short' | 'community' }) {
  const t = useMessages();
  const { channelId = '' } = useParams();
  const { data: channel, error } = useQuery(channelQuery(channelId));
  const { data: user } = useQuery(meQuery);
  const isKnown = Boolean(channel);
  const list = useInfiniteQuery({
    ...channelVideosQuery(channelId, 'regular'),
    enabled: isKnown && format === 'regular',
  });
  // The other pages need them too: without short videos there is no tab for them.
  const shorts = useInfiniteQuery({ ...channelVideosQuery(channelId, 'short'), enabled: isKnown });
  const shortVideos = shorts.data?.pages.flatMap((page) => page.items) ?? [];
  const hasShorts = format === 'short' || shortVideos.length > 0 || shorts.isError;

  const isOwner = Boolean(channel && user?.channelId === channel.id);

  const empty = (text: string) => (
    <EmptyState
      icon="video"
      actions={
        isOwner && (
          <Link to="/studio/new" className="button">
            {t.studio.addVideo}
          </Link>
        )
      }
    >
      {text}
    </EmptyState>
  );

  if (error instanceof ApiError && error.status === 404) return <NotFoundPage />;
  return (
    <main className="page page-catalog">
      <title>{pageTitle(channel?.title ?? t.catalog.channel)}</title>
      <div role="alert">
        {error && !channel && <p className="form-error">{errorMessage(error)(t)}</p>}
      </div>
      {channel && (
        <>
          <div className="channel-head">
            <Avatar name={channel.title} isLarge />
            <div className="channel-name">
              <h1>{channel.title}</h1>
              <p className="channel-facts">
                <span>@{channel.handle}</span>
                <span>{t.catalog.subscribers(channel.subscriberCount)}</span>
              </p>
            </div>
            {isOwner && (
              <Link to="/studio/channel" className="button button-quiet">
                {t.catalog.editChannel}
              </Link>
            )}
            <SubscribeButton channelId={channel.id} />
          </div>
          <NameStatus check={channel.check} note={t.studio.oldNameShown} />
          {channel.description && <p className="channel-description">{channel.description}</p>}
        </>
      )}
      {channel && (
        <Tabs
          label={t.catalog.channelSections}
          tabs={[
            { to: `/channels/${channel.id}`, text: t.catalog.heading, end: true },
            ...(hasShorts ? [{ to: `/channels/${channel.id}/shorts`, text: t.shorts.title }] : []),
            { to: `/channels/${channel.id}/community`, text: t.community.title },
          ]}
        />
      )}
      {(channel ?? !error) &&
        (format === 'community' ? (
          channel && <ChannelPosts channelId={channel.id} isOwner={isOwner} />
        ) : format === 'short' ? (
          <Shorts list={shorts} videos={shortVideos} empty={empty(t.shorts.emptyChannel)} />
        ) : (
          <VideoGrid
            list={list}
            origin={from('channel')}
            hideChannel
            empty={empty(shortVideos.length > 0 ? t.catalog.onlyShorts : t.catalog.emptyChannel)}
          />
        ))}
    </main>
  );
}

type ShortsProps = { list: UseInfiniteQueryResult; videos: VideoCard[]; empty: ReactNode };

function Shorts({ list, videos, empty }: ShortsProps) {
  const t = useMessages();
  return (
    <>
      {list.isPending && <p role="status">{t.common.loadingVideos}</p>}
      <div role="alert">
        {list.error && <p className="form-error">{errorMessage(list.error)(t)}</p>}
      </div>
      {list.isSuccess && videos.length === 0 && empty}
      <ul className="cards cards-short">
        {videos.map((video) => (
          <ShortCard key={video.id} video={video} source="channel" heading="h2" />
        ))}
      </ul>
      {list.hasNextPage && (
        <button
          type="button"
          className="button"
          disabled={list.isFetchingNextPage}
          onClick={() => void list.fetchNextPage()}
        >
          {t.common.showMore}
        </button>
      )}
    </>
  );
}
