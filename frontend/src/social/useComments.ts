import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import type { Comment } from '../api/client.ts';
import {
  commentsQuery,
  latestCommentsQuery,
  reload,
  repliesKey,
  threadsKey,
} from '../api/queries.ts';
import { openStream } from '../live/stream.ts';
import { useVisible } from '../live/useLive.ts';

const pollInterval = 30_000;

/**
 * The comments of a video. New ones of other people do not get into the list by
 * themselves, because they would move the text that the user reads or writes.
 * Guests have no stream and see them after a reload. Open threads read their
 * replies again after the same signal.
 */
export function useComments(videoId: string, userId: string | undefined) {
  const queryClient = useQueryClient();
  const isVisible = useVisible();
  const list = useInfiniteQuery(commentsQuery(videoId));
  const { data: latest, refetch } = useQuery({ ...latestCommentsQuery(videoId), enabled: false });
  const [isShowing, setShowing] = useState(false);

  // A hidden tab gives its connection back, see shareStream.
  useEffect(() => {
    if (!userId || !isVisible) return undefined;
    let timer: ReturnType<typeof setInterval> | undefined;
    // The first request may be older than the signal, so it is not waited for.
    const { queryKey } = latestCommentsQuery(videoId);
    const refresh = () => {
      void queryClient.cancelQueries({ queryKey }).then(() => refetch());
      void reload(queryClient, repliesKey(videoId));
      void reload(queryClient, threadsKey(videoId));
    };
    const close = openStream(`/videos/${videoId}/comments/stream`, {
      onEvent: refresh,
      onLive: (live) => {
        clearInterval(timer);
        if (live) refresh();
        else timer = setInterval(refresh, pollInterval);
      },
    });
    return () => {
      clearInterval(timer);
      close();
    };
  }, [queryClient, videoId, userId, isVisible, refetch]);

  const latestById = new Map((userId ? latest?.items : undefined)?.map((item) => [item.id, item]));
  const comments = new Map<string, Comment>();
  for (const item of list.data?.pages.flatMap((page) => page.items) ?? []) {
    if (comments.has(item.id)) continue;
    // The result of the check of an own comment changes only its label.
    const checked = item.author.id === userId ? latestById.get(item.id) : undefined;
    const isCurrent = checked && Date.parse(checked.updatedAt) >= Date.parse(item.updatedAt);
    const { replyCount, hasOwnHiddenReplies } = latestById.get(item.id) ?? item;
    comments.set(item.id, isCurrent ? checked : { ...item, replyCount, hasOwnHiddenReplies });
  }

  // When a shown comment is deleted, an older one takes its place in the latest
  // ones. It is not new, it is on the next page of the list.
  const last = list.hasNextPage ? [...comments.values()].at(-1) : undefined;
  const newCount = list.data
    ? [...latestById.values()].filter(
        (item) =>
          item.author.id !== userId &&
          !item.isDeleted &&
          !comments.has(item.id) &&
          (!last || Date.parse(item.createdAt) > Date.parse(last.createdAt)),
      ).length
    : 0;

  async function showNew() {
    setShowing(true);
    const { data, isSuccess } = await list.refetch();
    const first = data?.pages[0];
    if (isSuccess && first) queryClient.setQueryData(latestCommentsQuery(videoId).queryKey, first);
    setShowing(false);
  }

  return { list, comments: [...comments.values()], newCount, showNew, isShowing };
}
