import type { InfiniteData, QueryClient } from '@tanstack/react-query';
import type { Short } from '../api/client.ts';
import { shortsKey } from '../api/queries.ts';

type Pages = InfiniteData<{ items: Short[] }>;

/** Changes short videos in the feed on the page. It never loads again by itself. */
export function changeShorts(queryClient: QueryClient, change: (item: Short) => Short) {
  queryClient.setQueriesData<Pages>(
    { queryKey: shortsKey },
    (old) =>
      old && {
        ...old,
        pages: old.pages.map((page) => ({ ...page, items: page.items.map(change) })),
      },
  );
}
