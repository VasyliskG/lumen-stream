import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { Link, useParams } from 'react-router';
import { ApiError } from '../api/client.ts';
import { channelQuery, channelVideosQuery, meQuery } from '../api/queries.ts';
import { NotFoundPage } from '../pages/ErrorPage.tsx';
import { SubscribeButton } from '../social/SubscribeButton.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { count } from '../ui/format.ts';
import { VideoGrid } from './VideoGrid.tsx';

/** The public page of an author. */
export function ChannelVideosPage() {
  const { channelId = '' } = useParams();
  const { data: channel, error } = useQuery(channelQuery(channelId));
  const { data: user } = useQuery(meQuery);
  const list = useInfiniteQuery({ ...channelVideosQuery(channelId), enabled: Boolean(channel) });

  if (error instanceof ApiError && error.status === 404) return <NotFoundPage />;
  return (
    <main className="page page-catalog">
      <title>{`${channel?.title ?? 'Канал'} — lumen-stream`}</title>
      <div role="alert">
        {error && !channel && <p className="form-error">{errorMessage(error)}</p>}
      </div>
      {channel && (
        <>
          <div className="channel-head">
            <h1>{channel.title}</h1>
            <SubscribeButton channelId={channel.id} />
          </div>
          <p className="channel-facts">
            <span>@{channel.handle}</span>
            <span>
              {count(channel.subscriberCount, {
                one: 'підписник',
                few: 'підписники',
                many: 'підписників',
              })}
            </span>
            {user?.channelId === channel.id && <Link to="/studio/channel">Редагувати канал</Link>}
          </p>
          {channel.description && <p className="channel-description">{channel.description}</p>}
        </>
      )}
      {(channel ?? !error) && (
        <VideoGrid
          list={list}
          hideChannel
          empty={<p className="lead">На каналі ще немає опублікованих відео.</p>}
        />
      )}
    </main>
  );
}
