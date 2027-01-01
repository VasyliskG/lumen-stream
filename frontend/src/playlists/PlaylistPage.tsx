import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Link, useParams } from 'react-router';
import { api, ApiError, unwrap, type PlaylistDetails, type VideoCard } from '../api/client.ts';
import { meQuery, playlistQuery, playlistsKey } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import type { Text } from '../i18n/messages.ts';
import { NotFoundPage } from '../pages/ErrorPage.tsx';
import { cardUrl } from '../shorts/shortUrl.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { EmptyState } from '../ui/EmptyState.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { Icon } from '../ui/Icon.tsx';
import { NameStatus } from '../ui/NameStatus.tsx';
import { PageHead } from '../ui/PageHead.tsx';
import { Thumbnail } from '../ui/Thumbnail.tsx';
import { pageTitle } from '../ui/title.ts';
import { from } from '../watch/origin.ts';
import { playlistFacts } from './playlistInput.ts';
import { useDragOrder } from './useDragOrder.ts';

export function PlaylistPage() {
  const t = useMessages();
  const { playlistId = '' } = useParams();
  const { data: playlist, error, isPending } = useQuery(playlistQuery(playlistId));

  if (error instanceof ApiError && error.status === 404) return <NotFoundPage />;
  return (
    <main className="page page-wide">
      <title>{pageTitle(playlist?.title ?? t.playlists.playlist)}</title>
      {isPending && <p role="status">{t.playlists.loadingOne}</p>}
      <div role="alert">
        {error && !playlist && <p className="form-error">{errorMessage(error)(t)}</p>}
      </div>
      {playlist && <Videos key={playlist.id} playlist={playlist} />}
    </main>
  );
}

/** What the owner does with one video; `videos` is the list after it. */
type Change = { kind: 'move' | 'remove'; videoId: string; videos: VideoCard[] };

function Videos({ playlist }: { playlist: PlaylistDetails }) {
  const t = useMessages();
  const { data: user } = useQuery(meQuery);
  const change = useChange(playlist.id);
  const isOwner = user?.id === playlist.ownerId;
  const { videos } = playlist;
  const changedId = change.variables?.videoId;
  const failure = change.error && <p className="form-error">{changeError(change.error)(t)}</p>;

  const { list, start, styleOf, dragged } = useDragOrder(move);

  // The next change starts from the saved order, so it waits for the previous one.
  function apply(next: Change) {
    if (!change.isPending) change.mutate(next);
  }

  function move(from: number, to: number) {
    const video = videos[from];
    if (!video || to < 0 || to >= videos.length) return;
    const others = videos.filter(({ id }) => id !== video.id);
    apply({
      kind: 'move',
      videoId: video.id,
      videos: [...others.slice(0, to), video, ...others.slice(to)],
    });
  }

  return (
    <>
      <PageHead
        title={playlist.title}
        back={isOwner ? { to: '/playlists', text: t.playlists.mine } : undefined}
      />
      <p className="playlist-facts">{playlistFacts(t, playlist)}</p>
      <NameStatus
        check={playlist.check}
        note={playlist.isPublic ? t.playlists.hiddenUntilChecked : undefined}
      />
      {/* The video of a failed change may be gone from the list. */}
      <div role="alert">{!videos.some(({ id }) => id === changedId) && failure}</div>
      {videos.length === 0 && (
        <EmptyState icon="playlists">
          {isOwner ? t.playlists.emptyOwn : t.playlists.empty}
        </EmptyState>
      )}
      <ol ref={list} className={`videos${dragged === undefined ? '' : ' videos-moving'}`}>
        {videos.map((video, i) => (
          <li
            key={video.id}
            className={`video${isOwner ? ' video-movable' : ''}${i === dragged ? ' video-dragged' : ''}`}
            style={styleOf(i)}
          >
            {isOwner && (
              // Only for a pointer: the buttons of the row do the same from the keyboard.
              <span
                className="drag-handle"
                title={t.playlists.drag}
                aria-hidden="true"
                onPointerDown={(event) => {
                  if (!change.isPending) start(event, i);
                }}
              >
                <Icon name="drag" />
              </span>
            )}
            <Thumbnail video={video} />
            <div className="video-text">
              <h2>
                <Link to={cardUrl(video, playlist.id)} state={from('playlist')}>
                  {video.title}
                </Link>
              </h2>
              <p>
                <Link to={`/channels/${video.channel.id}`}>{video.channel.title}</Link>
              </p>
              {isOwner && (
                <>
                  {/* aria-disabled keeps the focus on the button at the end of the list. */}
                  <div className="playlist-actions">
                    <button
                      type="button"
                      className="link-button"
                      aria-label={t.playlists.moveUp(video.title)}
                      aria-disabled={i === 0}
                      onClick={() => move(i, i - 1)}
                    >
                      {t.playlists.up}
                    </button>
                    <button
                      type="button"
                      className="link-button"
                      aria-label={t.playlists.moveDown(video.title)}
                      aria-disabled={i === videos.length - 1}
                      onClick={() => move(i, i + 1)}
                    >
                      {t.playlists.down}
                    </button>
                    <button
                      type="button"
                      className="link-button danger"
                      aria-label={t.playlists.removeVideo(video.title)}
                      onClick={() =>
                        apply({
                          kind: 'remove',
                          videoId: video.id,
                          videos: videos.filter(({ id }) => id !== video.id),
                        })
                      }
                    >
                      {t.common.remove}
                    </button>
                    <span role="status" className="playlist-facts">
                      {video.id === changedId &&
                        change.isSuccess &&
                        t.playlists.place(i + 1, videos.length)}
                    </span>
                  </div>
                  <div role="alert">{video.id === changedId && failure}</div>
                </>
              )}
            </div>
          </li>
        ))}
      </ol>
    </>
  );
}

/** Shows a change at once and takes it back when the server refuses. */
function useChange(playlistId: string) {
  const queryClient = useQueryClient();
  const { recover401 } = useSignInRedirect();
  const { queryKey } = playlistQuery(playlistId);

  return useMutation({
    mutationFn: ({ kind, videoId, videos }: Change) =>
      unwrap(
        kind === 'move'
          ? api.PUT('/playlists/{playlistId}/videos', {
              params: { path: { playlistId } },
              body: { videoIds: videos.map(({ id }) => id) },
            })
          : api.DELETE('/playlists/{playlistId}/videos/{videoId}', {
              params: { path: { playlistId, videoId } },
            }),
      ),
    onMutate: async ({ videos }) => {
      await queryClient.cancelQueries({ queryKey });
      const previous = queryClient.getQueryData(queryKey);
      queryClient.setQueryData(
        queryKey,
        (old) => old && { ...old, videos, itemCount: videos.length },
      );
      return { previous };
    },
    onSuccess: (_data, { kind }) => {
      if (kind === 'remove') void queryClient.invalidateQueries({ queryKey: playlistsKey });
    },
    onError: (error, _change, context) => {
      if (context?.previous) queryClient.setQueryData(queryKey, context.previous);
      if (!recover401(error)) void queryClient.invalidateQueries({ queryKey });
    },
  });
}

function changeError(error: unknown): Text {
  if (error instanceof ApiError && error.status === 409) {
    return (t) => t.playlists.changed;
  }
  return errorMessage(error);
}
