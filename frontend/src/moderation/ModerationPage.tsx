import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/react-query';
import { useRef, useState } from 'react';
import { useSearchParams } from 'react-router';
import {
  moderationKey,
  moderationQueueKey,
  moderationQueueQuery,
  moderationStatsQuery,
} from '../api/queries.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { categoryLabel, categoryLabels } from './findings.ts';
import { ModerationNav } from './ModerationNav.tsx';
import { QueueCard } from './QueueCard.tsx';
import { Stats } from './Stats.tsx';

/** Content that waits for a moderator, the oldest first. */
export function ModerationPage() {
  const [params, setParams] = useSearchParams();
  const category = params.get('category') ?? '';
  const queue = useInfiniteQuery(moderationQueueQuery(category));
  const { data: stats } = useQuery(moderationStatsQuery(30));
  const forget = useForget(category);
  const notice = useRef<HTMLParagraphElement>(null);
  const [message, setMessage] = useState('');
  const items = queue.data?.pages.flatMap((page) => page.items) ?? [];

  const categories = new Set([
    ...Object.keys(categoryLabels),
    ...(stats?.categories.map((c) => c.category) ?? []),
    ...(category ? [category] : []),
  ]);

  return (
    <main className="page page-wide">
      <title>Модерація — lumen-stream</title>
      <div className="page-head">
        <h1>Модерація</h1>
        <button
          type="button"
          className="link-button"
          disabled={queue.isFetching}
          onClick={() => void queue.refetch()}
        >
          Оновити чергу
        </button>
      </div>
      <ModerationNav />
      <Stats />
      <div className="filter queue-filter">
        <label htmlFor="category">Причина</label>
        <select
          id="category"
          value={category}
          onChange={({ target }) =>
            setParams(target.value ? { category: target.value } : {}, { replace: true })
          }
        >
          <option value="">Усі</option>
          {[...categories].map((value) => (
            <option key={value} value={value}>
              {categoryLabel(value)}
            </option>
          ))}
        </select>
      </div>

      <p ref={notice} role="status" tabIndex={-1} className="queue-notice">
        {message}
      </p>
      {queue.isPending && <p>Завантажуємо чергу…</p>}
      <div role="alert">
        {queue.error && (
          <p className="form-error">
            {errorMessage(queue.error, 'Сервіс модерації не відповідає. Спробуйте трохи пізніше.')}
          </p>
        )}
      </div>
      {queue.data && items.length === 0 && !queue.hasNextPage && (
        <p className="lead">
          {category ? 'З такою причиною нічого не чекає.' : 'Черга порожня: усе перевірено.'}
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
          Показати ще
        </button>
      )}
    </main>
  );
}

/** Drops an item from the loaded lists and lets the other pages see the decision. */
function useForget(category: string) {
  const queryClient = useQueryClient();
  return async (id: string) => {
    // A list that is still loading could bring the item back.
    await queryClient.cancelQueries({ queryKey: moderationQueueKey });
    queryClient.setQueriesData<QueueData>({ queryKey: moderationQueueKey }, (old) =>
      old ? withoutItem(old, id) : old,
    );
    const left = queryClient.getQueryData(moderationQueueQuery(category).queryKey);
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
