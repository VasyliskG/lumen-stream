import type { HistoryItem } from '../api/client.ts';

/** From 0 to 1. Nothing for a video that is finished or has no known length. */
export function watchedPart({ video, positionMs, isFinished }: HistoryItem): number | undefined {
  if (isFinished || positionMs <= 0 || !video.durationMs) return undefined;
  return Math.min(1, positionMs / video.durationMs);
}
