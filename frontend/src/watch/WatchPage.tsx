import { useQuery } from '@tanstack/react-query';
import { Link, useParams } from 'react-router';
import { ApiError, type Video } from '../api/client.ts';
import { meQuery, videoQuery } from '../api/queries.ts';
import { catalogUrl } from '../catalog/filter.ts';
import { NotFoundPage } from '../pages/ErrorPage.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { formatDate, formatViews } from '../ui/format.ts';
import { AddToPlaylist } from '../playlists/AddToPlaylist.tsx';
import { Comments } from '../social/Comments.tsx';
import { LikeButton } from '../social/LikeButton.tsx';
import { SubscribeButton } from '../social/SubscribeButton.tsx';
import { Player } from './Player.tsx';

export function WatchPage() {
  const { videoId = '' } = useParams();
  const { data: video, error, isPending } = useQuery(videoQuery(videoId));

  if (error instanceof ApiError && error.status === 404) return <NotFoundPage />;
  return (
    <main className="watch">
      <title>{`${video?.title ?? 'Відео'} — lumen-stream`}</title>
      {isPending && <p role="status">Завантажуємо відео…</p>}
      <div role="alert">
        {error && !video && <p className="form-error">{errorMessage(error)}</p>}
      </div>
      {video && <Watch key={video.id} video={video} />}
    </main>
  );
}

function Watch({ video }: { video: Video }) {
  const { data: user } = useQuery(meQuery);
  const isOwner = user?.channelId === video.channel.id;

  return (
    <>
      <Player
        videoId={video.id}
        title={video.title}
        poster={video.thumbnailUrl}
        startMs={video.resumeAtMs ?? 0}
      />
      <div className="watch-text">
        {video.status !== 'published' && (
          <p className="notice">Відео ще не опубліковане: його бачать лише автор і модератори.</p>
        )}
        <h1>{video.title}</h1>
        <div className="watch-bar">
          <p className="watch-channel">
            <Link to={`/channels/${video.channel.id}`}>{video.channel.title}</Link>
          </p>
          <div className="watch-actions">
            <SubscribeButton channelId={video.channel.id} />
            <LikeButton video={video} />
            <AddToPlaylist videoId={video.id} />
          </div>
        </div>
        <p className="watch-facts">
          {video.publishedAt && (
            <>
              <span>{formatViews(video.viewCount)}</span>
              <span>{formatDate(video.publishedAt)}</span>
            </>
          )}
          <Link to={catalogUrl({ categoryId: video.category.id })}>{video.category.name}</Link>
          {isOwner && <Link to={`/studio/videos/${video.id}`}>Редагувати</Link>}
        </p>
        {video.description && <p className="watch-description">{video.description}</p>}
        {video.tags.length > 0 && (
          <ul className="tags" aria-label="Теги">
            {video.tags.map((tag) => (
              <li key={tag}>
                <Link to={catalogUrl({ tag })}>{tag}</Link>
              </li>
            ))}
          </ul>
        )}
        <Comments videoId={video.id} />
      </div>
    </>
  );
}
