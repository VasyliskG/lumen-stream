import { useInfiniteQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { useRef } from 'react';
import { Link } from 'react-router';
import { api, ApiError, unwrap, type HistoryItem } from '../api/client.ts';
import { historyQuery } from '../api/queries.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { formatDate, formatDuration } from '../ui/format.ts';
import { Thumbnail } from '../ui/Thumbnail.tsx';

/** Videos the signed-in user has watched, with the moment to continue from. */
export function HistoryPage() {
  const { data, error, isPending, hasNextPage, isFetchingNextPage, fetchNextPage } =
    useInfiniteQuery(historyQuery);
  const items = data?.pages.flatMap((page) => page.items) ?? [];

  return (
    <main className="page page-wide">
      <title>Історія — lumen-stream</title>
      <div className="page-head">
        <h1>Історія</h1>
        {items.length > 0 && <ClearHistory />}
      </div>
      {isPending && <p role="status">Завантажуємо історію…</p>}
      <div role="alert">{error && <p className="form-error">{errorMessage(error)}</p>}</div>
      {data && items.length === 0 && !hasNextPage && (
        <p className="lead">Тут з’являться відео, які ви дивилися.</p>
      )}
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
          Показати ще
        </button>
      )}
    </main>
  );
}

function HistoryRow({ item }: { item: HistoryItem }) {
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
        <p>{isFinished ? 'Переглянуто до кінця' : `Зупинка на ${formatDuration(positionMs)}`}</p>
        <p className="video-date">{formatDate(watchedAt)}</p>
        <div>
          <button
            type="button"
            className="link-button danger"
            aria-label={`Прибрати «${video.title}» з історії`}
            disabled={remove.isPending}
            onClick={() => remove.mutate()}
          >
            Прибрати
          </button>
        </div>
        <div role="alert">
          {remove.error && <p className="form-error">{errorMessage(remove.error)}</p>}
        </div>
      </div>
    </li>
  );
}

function ClearHistory() {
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
        Очистити історію
      </button>
      <dialog ref={dialog} className="dialog" aria-labelledby="clear-title">
        <h2 id="clear-title">Очистити всю історію?</h2>
        <p>Список переглянутих відео й місця зупинки буде видалено. Повернути їх не можна.</p>
        <div role="alert">
          {clear.error && <p className="form-error">{errorMessage(clear.error)}</p>}
        </div>
        <div className="form-actions">
          <button
            type="button"
            className="button button-danger"
            disabled={clear.isPending}
            onClick={() => clear.mutate()}
          >
            Очистити
          </button>
          <button type="button" className="link-button" onClick={() => dialog.current?.close()}>
            Залишити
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
