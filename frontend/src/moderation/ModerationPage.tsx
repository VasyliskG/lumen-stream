import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/react-query';
import { useRef } from 'react';
import { useSearchParams } from 'react-router';
import {
  moderationKey,
  moderationQueueKey,
  moderationQueueQuery,
  moderationStatsQuery,
} from '../api/queries.ts';
import type { QueueSource } from '../api/client.ts';
import { useMessages, useText } from '../i18n/context.ts';
import { labelOf } from '../i18n/messages.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { pageTitle } from '../ui/title.ts';
import { categoryLabel } from './findings.ts';
import { ModerationNav } from './ModerationNav.tsx';
import { QueueCard } from './QueueCard.tsx';
import { noService } from './rules.ts';
import { Stats } from './Stats.tsx';

/** Content that waits for a moderator, the oldest first. */
export function ModerationPage() {
  const t = useMessages();
  const [params, setParams] = useSearchParams();
  const category = params.get('category') ?? '';
  const source = readSource(params.get('source'));
  const queue = useInfiniteQuery(moderationQueueQuery(category, source));
  const { data: stats } = useQuery(moderationStatsQuery(30));
  const forget = useForget(category, source);
  const notice = useRef<HTMLParagraphElement>(null);
  const [message, setMessage] = useText();
  const items = queue.data?.pages.flatMap((page) => page.items) ?? [];

  const categories = new Set([
    ...Object.keys(t.moderation.categories),
    ...(stats?.categories.map((c) => c.category) ?? []),
    ...(category ? [category] : []),
  ]);

  function filter(name: 'category' | 'source', value: string) {
    const next = new URLSearchParams(params);
    if (value) next.set(name, value);
    else next.delete(name);
    setParams(next, { replace: true });
  }

  /** An address that somebody has typed can have any source. */
  function readSource(value: string | null): QueueSource | '' {
    return value && labelOf(t.moderation.sources, value) ? (value as QueueSource) : '';
  }

  return (
    <main className="page page-wide">
      <title>{pageTitle(t.common.workSections.moderation)}</title>
      <div className="page-head">
        <h1>{t.common.workSections.moderation}</h1>
        <button
          type="button"
          className="link-button"
          disabled={queue.isFetching}
          onClick={() => void queue.refetch()}
        >
          {t.moderation.refresh}
        </button>
      </div>
      <ModerationNav />
      <Stats />
      <div className="queue-filters">
        <div className="filter queue-filter">
          <label htmlFor="source">{t.moderation.source}</label>
          <select
            id="source"
            value={source}
            onChange={({ target }) => filter('source', target.value)}
          >
            <option value="">{t.moderation.allSources}</option>
            {Object.entries(t.moderation.sources).map(([value, label]) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </select>
        </div>
        <div className="filter queue-filter">
          <label htmlFor="category">{t.moderation.reason}</label>
          <select
            id="category"
            value={category}
            onChange={({ target }) => filter('category', target.value)}
          >
            <option value="">{t.moderation.allReasons}</option>
            {[...categories].map((value) => (
              <option key={value} value={value}>
                {categoryLabel(t, value)}
              </option>
            ))}
          </select>
        </div>
      </div>

      <p ref={notice} role="status" tabIndex={-1} className="queue-notice">
        {message}
      </p>
      {queue.isPending && <p>{t.moderation.loadingQueue}</p>}
      <div role="alert">
        {queue.error && <p className="form-error">{errorMessage(queue.error, noService)(t)}</p>}
      </div>
      {items.some((item) => !item.hasDetails) && <p className="notice">{t.moderation.noDetails}</p>}
      {queue.data && items.length === 0 && !queue.hasNextPage && (
        <p className="lead">
          {category || source ? t.moderation.emptyWithFilter : t.moderation.empty}
        </p>
      )}
      <ul className="queue">
        {items.map((item) => (
          <QueueCard
            key={item.id}
            item={item}
            onDone={(text, card) => {
              setMessage(text);
              // The card disappears, so the keyboard goes on from its neighbour.
              const next = card?.nextElementSibling ?? card?.previousElementSibling;
              (next instanceof HTMLElement ? next : notice.current)?.focus();
              void forget(item.id);
            }}
          />
        ))}
      </ul>
      {queue.hasNextPage && (
        <button
          type="button"
          className="button"
          disabled={queue.isFetchingNextPage}
          onClick={() => void queue.fetchNextPage()}
        >
          {t.common.showMore}
        </button>
      )}
    </main>
  );
}

/** Drops an item from the loaded lists and lets the other pages see the decision. */
function useForget(category: string, source: QueueSource | '') {
  const queryClient = useQueryClient();
  return async (id: string) => {
    // A list that is still loading could bring the item back.
    await queryClient.cancelQueries({ queryKey: moderationQueueKey });
    queryClient.setQueriesData<QueueData>({ queryKey: moderationQueueKey }, (old) =>
      old ? withoutItem(old, id) : old,
    );
    const left = queryClient.getQueryData(moderationQueueQuery(category, source).queryKey);
    // Every page of the queue is a request to the moderation service, and their
    // number is limited. The list is asked again only when nothing is left of it.
    const isEmpty = !left?.pages.some((page) => page.items.length > 0);
    await Promise.all([
      queryClient.invalidateQueries({
        queryKey: moderationQueueKey,
        refetchType: isEmpty ? 'active' : 'none',
      }),
      queryClient.invalidateQueries({
        predicate: ({ queryKey }) =>
          queryKey[0] !== 'me' &&
          !(queryKey[0] === moderationKey[0] && queryKey[1] === moderationQueueKey[1]),
      }),
    ]);
  };
}

type QueueData = { pages: { items: { id: string }[] }[] };

function withoutItem<T extends QueueData>(data: T, id: string): T {
  return {
    ...data,
    pages: data.pages.map((page) => ({
      ...page,
      items: page.items.filter((item) => item.id !== id),
    })),
  };
}
