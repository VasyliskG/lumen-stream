import type { WatchEvent } from '../api/client.ts';

const progressInterval = 10_000;
/** The server takes a skip only before this moment. */
const skipLimitMs = 3000;

export type Tracker = {
  playing: (positionMs: number) => void;
  /** Also comes when the player waits for the network. */
  paused: (positionMs: number) => void;
  /** Comes about twice a second and carries the time for the regular reports. */
  moved: (positionMs: number) => void;
  ended: (positionMs: number) => void;
  /**
   * The viewer went to another short video, and coming back starts a new viewing. Going on
   * to the next one right after the start tells that this one is not interesting.
   */
  left: (isForward: boolean) => void;
  /** Reports the last known position, when the application or the page is closed. */
  flush: () => void;
};

/**
 * Turns the events of the player into the same reports as on the site. One viewing lasts
 * from the first frame to the end of the video; playing it again starts a new one.
 *
 * There is no timer: Android stops the timers of the application while the video fills
 * the screen, because that is another window. The events of the player still come.
 */
export function trackWatching(
  report: (event: WatchEvent) => void,
  newId: () => string,
  now: () => number = Date.now,
): Tracker {
  let viewId: string | null = null;
  let isPlaying = false;
  let positionMs = 0;
  let reportedMs = -1;
  let reportedAt = 0;
  let hasEnded = false;

  function send(kind: WatchEvent['kind']) {
    if (!viewId || (kind === 'progress' && positionMs === reportedMs)) return;
    reportedMs = positionMs;
    reportedAt = now();
    report({ viewId, kind, positionMs });
  }

  return {
    playing(position) {
      positionMs = Math.round(position);
      isPlaying = true;
      if (viewId) return;
      viewId = newId();
      send('start');
    },
    paused(position) {
      positionMs = Math.round(position);
      isPlaying = false;
      send('progress');
    },
    moved(position) {
      positionMs = Math.round(position);
      if (isPlaying && now() - reportedAt >= progressInterval) send('progress');
    },
    ended(position) {
      positionMs = Math.round(position);
      isPlaying = false;
      send('finish');
      viewId = null;
      hasEnded = true;
    },
    left(isForward) {
      send(isForward && !hasEnded && positionMs < skipLimitMs ? 'skip' : 'progress');
      viewId = null;
      isPlaying = false;
      hasEnded = false;
    },
    flush: () => send('progress'),
  };
}
