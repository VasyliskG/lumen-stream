import { useInfiniteQuery } from '@tanstack/react-query';
import { Link } from 'react-router';
import { subscriptionsQuery } from '../api/queries.ts';
import { errorMessage } from '../ui/errorMessage.ts';

/** Channels the signed-in user follows. */
export function SubscriptionsPage() {
  const { data, error, isPending, hasNextPage, isFetchingNextPage, fetchNextPage } =
    useInfiniteQuery(subscriptionsQuery);
  const channels = data?.pages.flatMap((page) => page.items) ?? [];

  return (
    <main className="page">
      <title>Підписки — lumen-stream</title>
      <h1>Підписки</h1>
      {isPending && <p role="status">Завантажуємо підписки…</p>}
      <div role="alert">{error && <p className="form-error">{errorMessage(error)}</p>}</div>
      {data && channels.length === 0 && (
        <p className="lead">Ви ще не підписалися на жоден канал.</p>
      )}
      <ul className="subscriptions">
        {channels.map((channel) => (
          <li key={channel.id} className="subscription">
            <Link to={`/channels/${channel.id}`} className="subscription-title">
              {channel.title}
            </Link>
            <span className="subscription-handle">@{channel.handle}</span>
          </li>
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
