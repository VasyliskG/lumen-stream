import { Fragment, type ReactNode } from 'react';
import type { InfiniteData, UseInfiniteQueryResult } from '@tanstack/react-query';
import { Link } from 'react-router';
import type { VideoCard } from '../api/client.ts';
import { useProgress } from '../history/useProgress.ts';
import { useMessages } from '../i18n/context.ts';
import { cardUrl } from '../shorts/shortUrl.ts';
import { Avatar } from '../ui/Avatar.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { Icon } from '../ui/Icon.tsx';
import { Thumbnail } from '../ui/Thumbnail.tsx';
import type { from } from '../watch/origin.ts';
import { watchUrl } from '../watch/watchUrl.ts';

type VideoList = UseInfiniteQueryResult<InfiniteData<{ items: VideoCard[] }>>;

type VideoGridProps = {
  list: VideoList;
  /** From where the viewer comes to the videos, when the author may know it. */
  origin?: ReturnType<typeof from>;
  /** Shown instead of an empty list. */
  empty: ReactNode;
  /** The page is about one channel, so its name is not repeated. */
  hideChannel?: boolean;
  /** A short remark under a video. */
  note?: (video: VideoCard) => string | undefined;
  /** A button beside the facts of a video. */
  menu?: (video: VideoCard) => ReactNode;
  /** What stands in place of a video: null means nothing, undefined the usual card. */
  instead?: (video: VideoCard) => ReactNode;
  /** An item of the list that stands among the first videos. */
  shelf?: ReactNode;
};

/** How many videos stand before the shelf. */
const beforeShelf = 4;

export function VideoGrid(props: VideoGridProps) {
  const { list, origin, empty, hideChannel, note, menu, instead, shelf } = props;
  const t = useMessages();
  const progress = useProgress();
  const videos = list.data?.pages.flatMap((page) => page.items) ?? [];

  return (
    <>
      {list.isPending && <Skeleton />}
      <div role="alert">
        {list.error && <p className="form-error">{errorMessage(list.error)(t)}</p>}
      </div>
      {list.data && videos.length === 0 && empty}
      <ul className="cards" aria-busy={list.isPlaceholderData}>
        {videos.map((video, i) => {
          const replacement = instead?.(video);
          return (
            <Fragment key={video.id}>
              {i === beforeShelf && shelf}
              {replacement === undefined ? (
                <Card
                  video={video}
                  origin={origin}
                  progress={progress.get(video.id)}
                  hideChannel={hideChannel}
                  note={note?.(video)}
                  menu={menu?.(video)}
                />
              ) : (
                replacement && <li className="card card-hidden">{replacement}</li>
              )}
            </Fragment>
          );
        })}
        {list.data && videos.length <= beforeShelf && shelf}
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

type CardProps = {
  video: VideoCard;
  origin: VideoGridProps['origin'];
  progress?: number;
  hideChannel?: boolean;
  note?: string;
  menu?: ReactNode;
};

function Card({ video, origin, progress, hideChannel, note, menu }: CardProps) {
  const t = useMessages();
  const { title, channel, viewCount, publishedAt, moment } = video;
  return (
    <li className="card">
      <Thumbnail video={video} progress={progress} />
      <h2>
        <Link to={cardUrl(video)} state={origin}>
          {title}
        </Link>
      </h2>
      <div className="card-about">
        {!hideChannel && <Avatar name={channel.title} />}
        <div>
          {!hideChannel && (
            <p className="card-channel">
              <Link to={`/channels/${channel.id}`}>{channel.title}</Link>
            </p>
          )}
          <p className="card-facts">
            <span>{t.common.views(viewCount)}</span>
            <time dateTime={publishedAt} title={t.format.date(publishedAt)}>
              {t.format.ago(publishedAt)}
            </time>
          </p>
        </div>
        {menu && <div className="card-menu">{menu}</div>}
      </div>
      {moment && (
        <p className="card-moment">
          <Link
            to={watchUrl(video.id, undefined, moment.startMs)}
            state={origin}
            aria-label={t.catalog.saidAt(moment.phrase, t.format.duration(moment.startMs))}
          >
            <span className="card-moment-time">{t.format.duration(moment.startMs)}</span>{' '}
            {t.catalog.said(moment.phrase)}
          </Link>
        </p>
      )}
      {note && (
        <p className="card-note">
          <Icon name="lamp" />
          {note}
        </p>
      )}
    </li>
  );
}

/** Keeps the place of the first videos while they load. */
function Skeleton() {
  const t = useMessages();
  return (
    <>
      <p role="status" className="visually-hidden">
        {t.common.loadingVideos}
      </p>
      <div className="cards" aria-hidden="true">
        {Array.from({ length: 8 }, (_, i) => (
          <div key={i} className="card">
            <div className="thumbnail skeleton" />
            <div className="skeleton" />
            <div className="skeleton" />
          </div>
        ))}
      </div>
    </>
  );
}
