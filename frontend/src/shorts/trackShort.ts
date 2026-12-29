import type { WatchEvent } from '../api/client.ts';
import { trackWatching } from '../watch/watchEvents.ts';

/** The server calls a video skipped when the viewer leaves it earlier. */
const skipBefore = 3000;

/**
 * Reports how a short video in the element is watched. Every round is a new viewing.
 * The returned function stops it. When the viewer went on to the next video at once,
 * it reports that instead of the last position and returns true.
 */
export function trackShort(
  element: HTMLVideoElement,
  report: (event: WatchEvent) => void,
): (wentOn: boolean) => boolean {
  let first: { viewId: string; at: number } | undefined;
  let isFinished = false;
  let isLeaving = false;
  let last: WatchEvent | undefined;

  const stop = trackWatching(element, (event) => {
    if (event.kind === 'start') first ??= { viewId: event.viewId, at: Date.now() };
    if (event.kind === 'finish') isFinished = true;
    if (isLeaving) last = event;
    else report(event);
  });

  return (wentOn) => {
    isLeaving = true;
    stop();
    const positionMs = Math.round(element.currentTime * 1000);
    // The clock counts too: whoever stopped the video to look at it did not skip it.
    const isEarly = first && Date.now() - first.at < skipBefore && positionMs < skipBefore;
    if (wentOn && first && isEarly && !isFinished) {
      report({ viewId: first.viewId, kind: 'skip', positionMs });
      return true;
    }
    if (last) report(last);
    return false;
  };
}
