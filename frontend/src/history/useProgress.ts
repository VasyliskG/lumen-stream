import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { historyQuery, meQuery } from '../api/queries.ts';

/**
 * The watched part of videos, from 0 to 1, by the identifier of the video. Lists of
 * videos do not have it, so it comes from the history: the last watched videos are
 * enough, because older ones are rarely continued.
 */
export function useProgress(): ReadonlyMap<string, number> {
  const { data: user } = useQuery(meQuery);
  const { data } = useInfiniteQuery({ ...historyQuery, enabled: Boolean(user) });
  const progress = new Map<string, number>();
  if (!user) return progress;
  for (const { video, positionMs, isFinished } of data?.pages.flatMap((page) => page.items) ?? []) {
    if (!isFinished && positionMs > 0 && video.durationMs) {
      progress.set(video.id, Math.min(1, positionMs / video.durationMs));
    }
  }
  return progress;
}
