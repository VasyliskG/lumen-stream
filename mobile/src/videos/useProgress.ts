import { useInfiniteQuery } from '@tanstack/react-query';
import { historyQuery } from '../api/queries.ts';
import { useSession } from '../session/session.ts';

/**
 * The watched part of videos, from 0 to 1, by the identifier of the video. Lists of videos
 * do not have it, so it comes from the history: the last watched videos are enough.
 */
export function useProgress(): ReadonlyMap<string, number> {
  const { token } = useSession();
  const { data } = useInfiniteQuery({ ...historyQuery, enabled: token !== null });
  const progress = new Map<string, number>();
  if (!token) return progress;
  for (const { video, positionMs, isFinished } of data?.pages.flatMap((page) => page.items) ?? []) {
    if (!isFinished && positionMs > 0 && video.durationMs) {
      progress.set(video.id, Math.min(1, positionMs / video.durationMs));
    }
  }
  return progress;
}
