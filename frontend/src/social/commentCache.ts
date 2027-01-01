import type { InfiniteData, QueryClient } from '@tanstack/react-query';
import type { Comment, CommentPage } from '../api/client.ts';
import {
  commentsQuery,
  latestCommentsQuery,
  repliesKey,
  threadQuery,
  type Subject,
} from '../api/queries.ts';

/** Shows the new state of a comment everywhere on the page. Null takes it away. */
export function putComment(
  queryClient: QueryClient,
  subject: Subject,
  id: string,
  next: Comment | null,
) {
  const change = (page: CommentPage): CommentPage => ({
    ...page,
    items: page.items.flatMap((item) => (item.id !== id ? [item] : next ? [next] : [])),
  });
  for (const queryKey of [commentsQuery(subject).queryKey, repliesKey(subject)]) {
    queryClient.setQueriesData<InfiniteData<CommentPage>>(
      { queryKey },
      (old) => old && { ...old, pages: old.pages.map(change) },
    );
  }
  queryClient.setQueryData(latestCommentsQuery(subject).queryKey, (old) => old && change(old));
  queryClient.setQueryData(threadQuery(subject, id).queryKey, (old) => old && next);
}

/**
 * Asks how the first comment of a thread looks after a change: only the server
 * knows how many replies others see and whether an empty comment is still needed.
 */
export async function refreshThread(queryClient: QueryClient, subject: Subject, id: string) {
  const found = await queryClient.fetchQuery({ ...threadQuery(subject, id), staleTime: 0 });
  putComment(queryClient, subject, id, found);
}
