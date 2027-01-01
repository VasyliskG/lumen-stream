import type { InfiniteData, QueryClient } from '@tanstack/react-query';
import type { Post } from '../api/client.ts';
import { postQuery, postsKey } from '../api/queries.ts';

type Pages = InfiniteData<{ items: Post[] }>;

/** Changes a post on its page and in all lists. Null takes it away from the lists. */
export function changePost(
  queryClient: QueryClient,
  id: string,
  change: (post: Post) => Post | null,
) {
  queryClient.setQueryData(postQuery(id).queryKey, (old) => old && (change(old) ?? old));
  queryClient.setQueriesData<Pages>(
    { queryKey: postsKey },
    (old) =>
      old && {
        ...old,
        pages: old.pages.map((page) => ({
          ...page,
          items: page.items.flatMap((item) => (item.id === id ? (change(item) ?? []) : [item])),
        })),
      },
  );
}

/** An answer that is on its way may be older than the change on the page. */
export async function stopReadingPost(queryClient: QueryClient, id: string) {
  await Promise.all([
    queryClient.cancelQueries({ queryKey: postQuery(id).queryKey, exact: true }),
    queryClient.cancelQueries({ queryKey: postsKey }),
  ]);
}

/** Asks the server again: a change of one post can move the others. */
export async function refreshPosts(queryClient: QueryClient, id?: string) {
  await Promise.all([
    queryClient.invalidateQueries({ queryKey: postsKey }),
    id && queryClient.invalidateQueries({ queryKey: postQuery(id).queryKey, exact: true }),
  ]);
}
