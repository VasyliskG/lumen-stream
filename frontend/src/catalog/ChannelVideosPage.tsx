import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { Link, useParams } from 'react-router';
import { ApiError } from '../api/client.ts';
import { channelQuery, channelVideosQuery, meQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { NotFoundPage } from '../pages/ErrorPage.tsx';
import { SubscribeButton } from '../social/SubscribeButton.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { NameStatus } from '../ui/NameStatus.tsx';
import { pageTitle } from '../ui/title.ts';
import { VideoGrid } from './VideoGrid.tsx';

/** The public page of an author. */
export function ChannelVideosPage() {
  const t = useMessages();
  const { channelId = '' } = useParams();
  const { data: channel, error } = useQuery(channelQuery(channelId));
  const { data: user } = useQuery(meQuery);
  const list = useInfiniteQuery({ ...channelVideosQuery(channelId), enabled: Boolean(channel) });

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
            <h1>{channel.title}</h1>
            <SubscribeButton channelId={channel.id} />
          </div>
          <p className="channel-facts">
            <span>@{channel.handle}</span>
            <span>{t.catalog.subscribers(channel.subscriberCount)}</span>
            {user?.channelId === channel.id && (
              <Link to="/studio/channel">{t.catalog.editChannel}</Link>
            )}
          </p>
          <NameStatus check={channel.check} note={t.studio.oldNameShown} />
          {channel.description && <p className="channel-description">{channel.description}</p>}
        </>
      )}
      {(channel ?? !error) && (
        <VideoGrid
          list={list}
          hideChannel
          empty={<p className="lead">{t.catalog.emptyChannel}</p>}
        />
      )}
    </main>
  );
}
