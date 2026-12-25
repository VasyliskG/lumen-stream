import type { ReactNode } from 'react';
import type { InfiniteData, UseInfiniteQueryResult } from '@tanstack/react-query';
import { Link } from 'react-router';
import type { VideoCard } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { Thumbnail } from '../ui/Thumbnail.tsx';

type VideoList = UseInfiniteQueryResult<InfiniteData<{ items: VideoCard[] }>>;

type VideoGridProps = {
  list: VideoList;
  /** Shown instead of an empty list. */
  empty: ReactNode;
  /** The page is about one channel, so its name is not repeated. */
  hideChannel?: boolean;
  /** A short remark under a video. */
  note?: (video: VideoCard) => string | undefined;
};

export function VideoGrid({ list, empty, hideChannel, note }: VideoGridProps) {
  const t = useMessages();
  const videos = list.data?.pages.flatMap((page) => page.items) ?? [];

  return (
    <>
      {list.isPending && <p role="status">{t.common.loadingVideos}</p>}
      <div role="alert">
        {list.error && <p className="form-error">{errorMessage(list.error)(t)}</p>}
      </div>
      {list.data && videos.length === 0 && empty}
      <ul className="cards" aria-busy={list.isPlaceholderData}>
        {videos.map((video) => (
          <li key={video.id} className="card">
            <Thumbnail video={video} />
            <h2>
              <Link to={`/videos/${video.id}`}>{video.title}</Link>
            </h2>
            {!hideChannel && (
              <p className="card-channel">
                <Link to={`/channels/${video.channel.id}`}>{video.channel.title}</Link>
              </p>
            )}
            <p className="card-facts">
              <span>{t.common.views(video.viewCount)}</span>
              <span>{t.format.date(video.publishedAt)}</span>
            </p>
            {note && <p className="card-note">{note(video)}</p>}
          </li>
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
