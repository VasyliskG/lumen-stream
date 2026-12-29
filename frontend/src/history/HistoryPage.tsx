import { useInfiniteQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { Link } from 'react-router';
import { api, ApiError, unwrap, type HistoryItem } from '../api/client.ts';
import { historyQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { cardUrl } from '../shorts/shortUrl.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { ConfirmButton } from '../ui/ConfirmButton.tsx';
import { EmptyState } from '../ui/EmptyState.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { PageHead } from '../ui/PageHead.tsx';
import { Thumbnail } from '../ui/Thumbnail.tsx';
import { focusTitle, pageTitle } from '../ui/title.ts';
import { watchedPart } from './watchedPart.ts';

/** Videos the signed-in user has watched, with the moment to continue from. */
export function HistoryPage() {
  const t = useMessages();
  const { data, error, isPending, hasNextPage, isFetchingNextPage, fetchNextPage } =
    useInfiniteQuery(historyQuery);
  const items = data?.pages.flatMap((page) => page.items) ?? [];
  // The newest come first, so the days are in the right order too.
  const days = new Map<string, HistoryItem[]>();
  for (const item of items) {
    const day = t.format.calendarDay(item.watchedAt);
    days.set(day, [...(days.get(day) ?? []), item]);
  }

  return (
    <main className="page page-wide">
      <title>{pageTitle(t.common.history)}</title>
      <PageHead title={t.common.history} actions={items.length > 0 && <ClearHistory />} />
      {isPending && <p role="status">{t.history.loading}</p>}
      <div role="alert">{error && <p className="form-error">{errorMessage(error)(t)}</p>}</div>
      {data && items.length === 0 && !hasNextPage && (
        <EmptyState icon="history">{t.history.empty}</EmptyState>
      )}
      {[...days].map(([day, watched]) => (
        <section key={day} className="day" aria-label={day}>
          <h2>{day}</h2>
          <ul className="videos">
            {watched.map((item) => (
              <HistoryRow key={item.video.id} item={item} />
            ))}
          </ul>
        </section>
      ))}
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
      <Thumbnail video={video} progress={isFinished ? 1 : watchedPart(item)} />
      <div className="video-text">
        <h3>
          <Link to={cardUrl(video)}>{video.title}</Link>
        </h3>
        <p>
          <Link to={`/channels/${video.channel.id}`}>{video.channel.title}</Link>
        </p>
        <p className="video-date">
          <span>
            {isFinished ? t.history.finished : t.history.stoppedAt(t.format.duration(positionMs))}
          </span>
          <time dateTime={watchedAt}>{t.format.time(watchedAt)}</time>
        </p>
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
  const forget = useForget();
  const { recover401 } = useSignInRedirect();
  return (
    <ConfirmButton
      label={t.history.clear}
      confirmLabel={t.history.clearConfirm}
      question={t.history.clearQuestion}
      text={t.history.clearText}
      isDanger
      onConfirm={async () => {
        try {
          await unwrap(api.DELETE('/history'));
        } catch (error) {
          return recover401(error) ? null : errorMessage(error);
        }
        return undefined;
      }}
      onDone={() => {
        focusTitle();
        void forget();
      }}
    />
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
