import type { ReactNode } from 'react';
import type { InfiniteData, UseInfiniteQueryResult } from '@tanstack/react-query';
import type { Post } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { PostCard } from './PostCard.tsx';

type Props = {
  list: UseInfiniteQueryResult<InfiniteData<{ items: Post[] }>>;
  /** Shown instead of an empty list. */
  empty: ReactNode;
};

export function PostList({ list, empty }: Props) {
  const t = useMessages();
  // A new post moves the others, so two pages can have the same one.
  const posts = [
    ...new Map(
      list.data?.pages.flatMap((page) => page.items).map((post) => [post.id, post]),
    ).values(),
  ];
  return (
    <>
      {list.isPending && <p role="status">{t.community.loading}</p>}
      <div role="alert">
        {list.error && <p className="form-error">{errorMessage(list.error)(t)}</p>}
      </div>
      {list.data && posts.length === 0 && empty}
      <ul className="posts">
        {posts.map((post) => (
          <li key={post.id}>
            <PostCard post={post} />
          </li>
        ))}
      </ul>
      {list.hasNextPage && (
        <button
          type="button"
          className="button"
          disabled={list.isFetchingNextPage}
          onClick={() => void list.fetchNextPage()}
        >
          {t.common.showMore}
        </button>
      )}
    </>
  );
}
