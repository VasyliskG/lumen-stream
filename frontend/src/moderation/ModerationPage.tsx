import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { Link, useSearchParams } from 'react-router';
import {
  moderationKey,
  moderationQueueKey,
  moderationQueueQuery,
  moderationStatsQuery,
} from '../api/queries.ts';
import type { QueueSource } from '../api/client.ts';
import { useMessages, useText } from '../i18n/context.ts';
import { labelOf, type Text } from '../i18n/messages.ts';
import { EmptyState } from '../ui/EmptyState.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { PageHead } from '../ui/PageHead.tsx';
import { pageTitle } from '../ui/title.ts';
import { categoryLabel } from './findings.ts';
import { ModerationNav } from './ModerationNav.tsx';
import { QueueDetails } from './QueueDetails.tsx';
import { QueueList } from './QueueList.tsx';
import { noService } from './rules.ts';
import { Stats } from './Stats.tsx';
import { useQueueKeys } from './useQueueKeys.ts';

/** Where the focus goes when the page shows this item, or whatever is left without `left`. */
type FocusRequest = { id: string } | { left: string };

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

  const openId = params.get('item');
  const isOpen = items.some(({ id }) => id === openId);
  // A wide screen has a place for an item from the start, a phone shows the list.
  const shownAt = isOpen ? items.findIndex(({ id }) => id === openId) : 0;
  const shown = items[shownAt];
  const details = useRef<HTMLElement>(null);
  const shownId = useRef<string>(undefined);
  const [focusRequest, setFocusRequest] = useState<FocusRequest>();
  const doneRequest = useRef<FocusRequest>(undefined);

  useEffect(() => {
    shownId.current = shown?.id;
    if (!focusRequest || doneRequest.current === focusRequest) return;
    if ('id' in focusRequest ? openId !== focusRequest.id : shown?.id === focusRequest.left) return;
    if (!shown && queue.isFetching) return;
    doneRequest.current = focusRequest;
    const target = shown ? details.current : notice.current;
    target?.focus({ preventScroll: true });
    // The next item starts from its beginning, but the page does not jump without need.
    if (target && target.getBoundingClientRect().top < 0) target.scrollIntoView();
  }, [focusRequest, openId, shown, queue.isFetching]);

  function addressOf(id?: string) {
    const next = new URLSearchParams(params);
    if (id) next.set('item', id);
    else next.delete('item');
    return next;
  }

  function open(id: string) {
    setFocusRequest({ id });
    setParams(addressOf(id), { replace: isOpen, preventScrollReset: true });
  }

  const hasNext = shownAt + 1 < items.length || queue.hasNextPage;

  async function openNext() {
    let next = items[shownAt + 1];
    if (!next && queue.hasNextPage && !queue.isFetchingNextPage) {
      const { data } = await queue.fetchNextPage();
      next = data?.pages.flatMap((page) => page.items)[shownAt + 1];
      if (shownId.current !== shown?.id) return; // the moderator has gone on meanwhile
    }
    if (next) open(next.id);
  }

  useQueueKeys(
    {
      j: () => {
        // The first press only enters the queue.
        if (shown && !details.current?.parentElement?.contains(document.activeElement)) {
          open(shown.id);
        } else void openNext();
      },
      k: () => {
        const previous = items[shownAt - 1] ?? shown;
        if (previous) open(previous.id);
      },
    },
    'page',
  );

  function afterDecision(id: string, text: Text) {
    setMessage(text);
    // The moderator may have opened another item while the server was thinking.
    if (shownId.current === id) {
      const at = items.findIndex((item) => item.id === id);
      const next = items[at + 1] ?? items[at - 1];
      if (next) open(next.id);
      else {
        setFocusRequest({ left: id });
        setParams(addressOf(), { replace: true, preventScrollReset: true });
      }
    }
    void forget(id);
  }

  const categories = new Set([
    ...Object.keys(t.moderation.categories),
    ...(stats?.categories.map((c) => c.category) ?? []),
    ...(category ? [category] : []),
  ]);

  function filter(name: 'category' | 'source', value: string) {
    const next = addressOf();
    if (value) next.set(name, value);
    else next.delete(name);
    setParams(next, { replace: true });
  }

  /** An address that somebody has typed can have any source. */
  function readSource(value: string | null): QueueSource | '' {
    return value && labelOf(t.moderation.sources, value) ? (value as QueueSource) : '';
  }

  return (
    <main className="page page-wide queue-page">
      <title>{pageTitle(t.common.workSections.moderation)}</title>
      <PageHead
        title={t.common.workSections.moderation}
        actions={
          <button
            type="button"
            className="link-button"
            disabled={queue.isFetching}
            onClick={() => void queue.refetch()}
          >
            {t.moderation.refresh}
          </button>
        }
        tabs={<ModerationNav />}
      />
      <div className="queue-tools">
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
        <Stats />
      </div>

      <p ref={notice} role="status" tabIndex={-1} className="queue-message">
        {message}
      </p>
      {queue.isPending && <p>{t.moderation.loadingQueue}</p>}
      <div role="alert">
        {queue.error && <p className="form-error">{errorMessage(queue.error, noService)(t)}</p>}
      </div>
      {items.some((item) => !item.hasDetails) && <p className="notice">{t.moderation.noDetails}</p>}
      {queue.data && items.length === 0 && !queue.hasNextPage && !queue.isFetching && (
        <div className={category || source ? undefined : 'queue-clear'}>
          <EmptyState icon={category || source ? 'search' : 'moderation'}>
            {category || source ? t.moderation.emptyWithFilter : t.moderation.empty}
          </EmptyState>
        </div>
      )}
      {(shown || queue.hasNextPage) && (
        <div className="queue-panes" data-open={isOpen}>
          <div className="queue-side">
            <p className="queue-keys">{t.moderation.keysHint}</p>
            <QueueList
              items={items}
              shownId={shown?.id}
              isOpen={isOpen}
              addressOf={(id) => `?${addressOf(id)}`}
              onOpen={(id) => setFocusRequest({ id })}
            />
            {queue.hasNextPage && (
              <button
                type="button"
                className="button button-quiet"
                disabled={queue.isFetchingNextPage}
                onClick={() => void queue.fetchNextPage()}
              >
                {t.common.showMore}
              </button>
            )}
          </div>
          {shown && (
            <div className="queue-main">
              <div className="queue-back">
                <Link
                  to={`?${addressOf()}`}
                  preventScrollReset
                  onClick={() =>
                    // The list appears after the item is closed.
                    setTimeout(() => document.getElementById(`queue-${shown.id}`)?.focus())
                  }
                >
                  {t.moderation.toQueue}
                </Link>
                {hasNext && (
                  <button type="button" className="link-button" onClick={() => void openNext()}>
                    {t.moderation.next}
                  </button>
                )}
              </div>
              <QueueDetails
                key={shown.id}
                ref={details}
                item={shown}
                onDone={(text) => afterDecision(shown.id, text)}
                onNext={hasNext ? () => void openNext() : undefined}
              />
            </div>
          )}
        </div>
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
        // A decision changes nothing in the rules and thresholds.
        predicate: ({ queryKey }) =>
          queryKey[0] === moderationKey[0] ? queryKey[1] === 'stats' : queryKey[0] !== 'me',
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
