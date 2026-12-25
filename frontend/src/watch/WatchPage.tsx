import { useQuery } from '@tanstack/react-query';
import { Link, useParams } from 'react-router';
import { ApiError, type Video } from '../api/client.ts';
import { meQuery, videoQuery } from '../api/queries.ts';
import { catalogUrl } from '../catalog/filter.ts';
import { useMessages } from '../i18n/context.ts';
import { NotFoundPage } from '../pages/ErrorPage.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { AddToPlaylist } from '../playlists/AddToPlaylist.tsx';
import { Comments } from '../social/Comments.tsx';
import { LikeButton } from '../social/LikeButton.tsx';
import { ReportButton } from '../social/ReportButton.tsx';
import { SubscribeButton } from '../social/SubscribeButton.tsx';
import { pageTitle } from '../ui/title.ts';
import { Player } from './Player.tsx';
import { SimilarVideos } from './SimilarVideos.tsx';

export function WatchPage() {
  const t = useMessages();
  const { videoId = '' } = useParams();
  const { data: video, error, isPending } = useQuery(videoQuery(videoId));

  if (error instanceof ApiError && error.status === 404) return <NotFoundPage />;
  return (
    <main className="watch">
      <title>{pageTitle(video?.title ?? t.common.video)}</title>
      {isPending && <p role="status">{t.common.loadingVideo}</p>}
      <div role="alert">
        {error && !video && <p className="form-error">{errorMessage(error)(t)}</p>}
      </div>
      {video && <Watch key={video.id} video={video} />}
    </main>
  );
}

function Watch({ video }: { video: Video }) {
  const t = useMessages();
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
      <div className="watch-body">
        <div className="watch-text">
          {video.status !== 'published' && <p className="notice">{t.watch.notPublished}</p>}
          <h1>{video.title}</h1>
          <div className="watch-bar">
            <p className="watch-channel">
              <Link to={`/channels/${video.channel.id}`}>{video.channel.title}</Link>
            </p>
            <div className="watch-actions">
              <SubscribeButton channelId={video.channel.id} />
              <LikeButton video={video} />
              <AddToPlaylist videoId={video.id} />
              {video.status === 'published' && !isOwner && (
                <ReportButton contentType="video" contentId={video.id} className="toggle" />
              )}
            </div>
          </div>
          <p className="watch-facts">
            {video.publishedAt && (
              <>
                <span>{t.common.views(video.viewCount)}</span>
                <span>{t.format.date(video.publishedAt)}</span>
              </>
            )}
            <Link to={catalogUrl({ categoryId: video.category.id })}>
              {t.common.categoryName(video.category)}
            </Link>
            {isOwner && <Link to={`/studio/videos/${video.id}`}>{t.watch.editVideo}</Link>}
          </p>
          {video.description && <p className="watch-description">{video.description}</p>}
          {video.tags.length > 0 && (
            <ul className="tags" aria-label={t.common.tags}>
              {video.tags.map((tag) => (
                <li key={tag}>
                  <Link to={catalogUrl({ tag })}>{tag}</Link>
                </li>
              ))}
            </ul>
          )}
        </div>
        <SimilarVideos videoId={video.id} />
        <div className="watch-comments">
          <Comments videoId={video.id} />
        </div>
      </div>
    </>
  );
}
