import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { Link, useParams, useSearchParams } from 'react-router';
import { ApiError, type Video } from '../api/client.ts';
import { meQuery, playlistQuery, similarVideosQuery, videoQuery } from '../api/queries.ts';
import { catalogUrl } from '../catalog/filter.ts';
import { useMessages } from '../i18n/context.ts';
import { NotFoundPage } from '../pages/ErrorPage.tsx';
import { AddToPlaylist } from '../playlists/AddToPlaylist.tsx';
import { Comments } from '../social/Comments.tsx';
import { LikeButton } from '../social/LikeButton.tsx';
import { ReportButton } from '../social/ReportButton.tsx';
import { SubscribeButton } from '../social/SubscribeButton.tsx';
import { Avatar } from '../ui/Avatar.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { pageTitle } from '../ui/title.ts';
import { Description } from './Description.tsx';
import type { NextVideo } from './EndScreen.tsx';
import { Player } from './Player.tsx';
import { from } from './origin.ts';
import { PlaylistQueue } from './PlaylistQueue.tsx';
import { SimilarVideos } from './SimilarVideos.tsx';
import { startOf, watchUrl } from './watchUrl.ts';

export function WatchPage() {
  const t = useMessages();
  const { videoId = '' } = useParams();
  const { data: video, error, isPending } = useQuery(videoQuery(videoId));
  // Stays when the viewer goes to the next video.
  const [isWide, setWide] = useState(false);

  if (error instanceof ApiError && error.status === 404) return <NotFoundPage />;
  return (
    <main className="watch" data-wide={isWide || undefined}>
      <title>{pageTitle(video?.title ?? t.common.video)}</title>
      {isPending && (
        <div className="player">
          <div className="player-screen">
            <div className="player-waiting" role="status">
              <span className="visually-hidden">{t.common.loadingVideo}</span>
            </div>
          </div>
        </div>
      )}
      <div role="alert">
        {error && !video && <p className="form-error">{errorMessage(error)(t)}</p>}
      </div>
      {video && <Watch key={video.id} video={video} isWide={isWide} onWide={setWide} />}
    </main>
  );
}

type WatchProps = { video: Video; isWide: boolean; onWide: (isWide: boolean) => void };

function Watch({ video, isWide, onWide }: WatchProps) {
  const t = useMessages();
  const { data: user } = useQuery(meQuery);
  const isOwner = user?.channelId === video.channel.id;
  const { data: similar } = useQuery(similarVideosQuery(video.id));
  const [search] = useSearchParams();
  const listId = search.get('list') ?? '';
  // Without the playlist, or when it is gone, this is the usual page.
  const { data: list } = useQuery({ ...playlistQuery(listId), enabled: listId !== '' });
  const place = list?.videos.findIndex(({ id }) => id === video.id) ?? -1;
  const playlist = place >= 0 ? list : undefined;

  function nextVideo(): NextVideo | undefined {
    const inPlaylist = playlist?.videos[place + 1];
    if (inPlaylist)
      return {
        video: inPlaylist,
        to: watchUrl(inPlaylist.id, playlist.id),
        state: from('playlist'),
      };
    const first = similar?.[0];
    return first && { video: first, to: watchUrl(first.id), state: from('similar') };
  }

  return (
    <>
      <Player
        videoId={video.id}
        title={video.title}
        poster={video.thumbnailUrl}
        startMs={startOf(search) ?? video.resumeAtMs ?? 0}
        durationMs={video.durationMs}
        subtitles={video.subtitles}
        next={nextVideo()}
        isWide={isWide}
        onWide={onWide}
      />
      <div className="watch-text">
        {video.status !== 'published' && <p className="notice">{t.watch.notPublished}</p>}
        <h1>{video.title}</h1>
        <div className="watch-bar">
          <div className="watch-channel">
            <Avatar name={video.channel.title} />
            <Link to={`/channels/${video.channel.id}`}>{video.channel.title}</Link>
            <SubscribeButton channelId={video.channel.id} />
          </div>
          <div className="watch-actions" role="group" aria-label={t.watch.actions}>
            <LikeButton
              subject={{ kind: 'video', id: video.id }}
              likeCount={video.likeCount}
              isLiked={video.isLiked}
            />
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
              <time dateTime={video.publishedAt} title={t.format.date(video.publishedAt)}>
                {t.format.ago(video.publishedAt)}
              </time>
            </>
          )}
          <Link to={catalogUrl({ categoryId: video.category.id })}>
            {t.common.categoryName(video.category)}
          </Link>
          {isOwner && <Link to={`/studio/videos/${video.id}`}>{t.watch.editVideo}</Link>}
        </p>
        {video.description && <Description text={video.description} />}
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
      <div className="watch-side">
        {playlist && <PlaylistQueue playlist={playlist} videoId={video.id} />}
        <SimilarVideos videoId={video.id} />
      </div>
      <div className="watch-comments">
        <Comments subject={{ kind: 'video', id: video.id }} />
      </div>
    </>
  );
}
