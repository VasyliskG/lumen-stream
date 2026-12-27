import { useInfiniteQuery } from '@tanstack/react-query';
import { Link } from 'react-router';
import { subscriptionsQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { Avatar } from '../ui/Avatar.tsx';
import { EmptyState } from '../ui/EmptyState.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { PageHead } from '../ui/PageHead.tsx';
import { pageTitle } from '../ui/title.ts';

/** Channels the signed-in user follows. */
export function SubscriptionsPage() {
  const t = useMessages();
  const { data, error, isPending, hasNextPage, isFetchingNextPage, fetchNextPage } =
    useInfiniteQuery(subscriptionsQuery);
  const channels = data?.pages.flatMap((page) => page.items) ?? [];

  return (
    <main className="page page-wide">
      <title>{pageTitle(t.common.subscriptions)}</title>
      <PageHead title={t.common.subscriptions} />
      {isPending && <p role="status">{t.social.loadingSubscriptions}</p>}
      <div role="alert">{error && <p className="form-error">{errorMessage(error)(t)}</p>}</div>
      {data && channels.length === 0 && (
        <EmptyState icon="subscriptions">{t.social.noSubscriptions}</EmptyState>
      )}
      <ul className="subscriptions">
        {channels.map((channel) => (
          <li key={channel.id} className="subscription">
            <Avatar name={channel.title} />
            <div>
              <Link to={`/channels/${channel.id}`}>{channel.title}</Link>
              <p>@{channel.handle}</p>
            </div>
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
