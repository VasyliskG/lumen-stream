import { useInfiniteQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { useRef } from 'react';
import { Link } from 'react-router';
import { api, ApiError, unwrap, type HistoryItem } from '../api/client.ts';
import { historyQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { Thumbnail } from '../ui/Thumbnail.tsx';
import { pageTitle } from '../ui/title.ts';

/** Videos the signed-in user has watched, with the moment to continue from. */
export function HistoryPage() {
  const t = useMessages();
  const { data, error, isPending, hasNextPage, isFetchingNextPage, fetchNextPage } =
    useInfiniteQuery(historyQuery);
  const items = data?.pages.flatMap((page) => page.items) ?? [];

  return (
    <main className="page page-wide">
      <title>{pageTitle(t.common.history)}</title>
      <div className="page-head">
        <h1>{t.common.history}</h1>
        {items.length > 0 && <ClearHistory />}
      </div>
      {isPending && <p role="status">{t.history.loading}</p>}
      <div role="alert">{error && <p className="form-error">{errorMessage(error)(t)}</p>}</div>
      {data && items.length === 0 && !hasNextPage && <p className="lead">{t.history.empty}</p>}
      <ul className="videos">
        {items.map((item) => (
          <HistoryRow key={item.video.id} item={item} />
        ))}
      </ul>
      {hasNextPage && (
        <button
          type="button"
          className="button"
          disabled={isFetchingNextPage}
          onClick={() => void fetchNextPage()}
        >
          {t.common.showMore}
        </button>
      )}
    </main>
  );
}

function HistoryRow({ item }: { item: HistoryItem }) {
  const t = useMessages();
  const { video, positionMs, isFinished, watchedAt } = item;
  const forget = useForget();
  const { recover401 } = useSignInRedirect();
  const remove = useMutation({
    mutationFn: async () => {
      try {
        await unwrap(api.DELETE('/history/{videoId}', { params: { path: { videoId: video.id } } }));
      } catch (error) {
        // Already removed in another tab.
        if (!(error instanceof ApiError && error.status === 404)) throw error;
      }
    },
    onSuccess: () => forget(video.id),
    onError: (error) => {
      recover401(error);
    },
  });

  return (
    <li className="video">
      <Thumbnail video={video} />
      <div className="video-text">
        <h2>
          <Link to={`/videos/${video.id}`}>{video.title}</Link>
        </h2>
        <p>
          <Link to={`/channels/${video.channel.id}`}>{video.channel.title}</Link>
        </p>
        <p>
          {isFinished ? t.history.finished : t.history.stoppedAt(t.format.duration(positionMs))}
        </p>
        <p className="video-date">{t.format.date(watchedAt)}</p>
        <div>
          <button
            type="button"
            className="link-button danger"
            aria-label={t.history.removeVideo(video.title)}
            disabled={remove.isPending}
            onClick={() => remove.mutate()}
          >
            {t.common.remove}
          </button>
        </div>
        <div role="alert">
          {remove.error && <p className="form-error">{errorMessage(remove.error)(t)}</p>}
        </div>
      </div>
    </li>
  );
}

function ClearHistory() {
  const t = useMessages();
  const dialog = useRef<HTMLDialogElement>(null);
  const forget = useForget();
  const { recover401 } = useSignInRedirect();
  const clear = useMutation({
    mutationFn: () => unwrap(api.DELETE('/history')),
    onSuccess: () => forget(),
    onError: (error) => {
      recover401(error);
    },
  });

  return (
    <>
      <button
        type="button"
        className="link-button danger"
        onClick={() => dialog.current?.showModal()}
      >
        {t.history.clear}
      </button>
      <dialog ref={dialog} className="dialog" aria-labelledby="clear-title">
        <h2 id="clear-title">{t.history.clearQuestion}</h2>
        <p>{t.history.clearText}</p>
        <div role="alert">
          {clear.error && <p className="form-error">{errorMessage(clear.error)(t)}</p>}
        </div>
        <div className="form-actions">
          <button
            type="button"
            className="button button-danger"
            disabled={clear.isPending}
            onClick={() => clear.mutate()}
          >
            {t.history.clearConfirm}
          </button>
          <button type="button" className="link-button" onClick={() => dialog.current?.close()}>
            {t.common.keep}
          </button>
        </div>
      </dialog>
    </>
  );
}

/** Drops one video, or all of them, from what the browser remembers. */
function useForget() {
  const queryClient = useQueryClient();
  const { queryKey } = historyQuery;
  return async (videoId?: string) => {
    // A list that is still loading could bring the removed videos back.
    await queryClient.cancelQueries({ queryKey });
    queryClient.setQueryData(
      queryKey,
      (old) =>
        old && {
          ...old,
          pages: old.pages.map((page) => ({
            ...page,
            items: videoId ? page.items.filter(({ video }) => video.id !== videoId) : [],
          })),
        },
    );
    // The saved pages of the videos still know where the user stopped.
    queryClient.removeQueries({ queryKey: videoId ? ['video', videoId] : ['video'] });
    await queryClient.invalidateQueries({ queryKey });
  };
}
