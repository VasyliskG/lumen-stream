import { useInfiniteQuery } from '@tanstack/react-query';
import { Link } from 'react-router';
import { subscriptionsQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { pageTitle } from '../ui/title.ts';

/** Channels the signed-in user follows. */
export function SubscriptionsPage() {
  const t = useMessages();
  const { data, error, isPending, hasNextPage, isFetchingNextPage, fetchNextPage } =
    useInfiniteQuery(subscriptionsQuery);
  const channels = data?.pages.flatMap((page) => page.items) ?? [];

  return (
    <main className="page">
      <title>{pageTitle(t.common.subscriptions)}</title>
      <h1>{t.common.subscriptions}</h1>
      {isPending && <p role="status">{t.social.loadingSubscriptions}</p>}
      <div role="alert">{error && <p className="form-error">{errorMessage(error)(t)}</p>}</div>
      {data && channels.length === 0 && <p className="lead">{t.social.noSubscriptions}</p>}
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
          {t.common.showMore}
        </button>
      )}
    </main>
  );
}
