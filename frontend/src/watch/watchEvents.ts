import type { WatchEvent } from '../api/client.ts';

const progressInterval = 10_000;

/**
 * Reports how the video in the element is watched. One viewing lasts from the
 * first frame to the end of the video; playing it again starts a new one.
 * Returns a function that reports the last position and stops.
 */
export function trackWatching(
  element: HTMLVideoElement,
  report: (event: WatchEvent) => void,
): () => void {
  let viewId: string | null = null;
  let positionMs = 0;
  let reportedMs = -1;
  let timer: number | undefined;

  function send(kind: WatchEvent['kind']) {
    // While the player loads new links, the element is empty and stands at zero.
    if (element.readyState >= HTMLMediaElement.HAVE_CURRENT_DATA) {
      positionMs = Math.round(element.currentTime * 1000);
    }
    if (!viewId || (kind === 'progress' && positionMs === reportedMs)) return;
    reportedMs = positionMs;
    report({ viewId, kind, positionMs });
  }
  const sendProgress = () => send('progress');

  function onPlaying() {
    // The event also comes after every seek and every wait for the network.
    timer ??= window.setInterval(sendProgress, progressInterval);
    if (viewId) return;
    viewId = crypto.randomUUID();
    send('start');
  }
  function stopTimer() {
    window.clearInterval(timer);
    timer = undefined;
  }
  function onPause() {
    stopTimer();
    if (!element.ended) sendProgress(); // the end has its own event
  }
  function onEnded() {
    stopTimer();
    send('finish');
    viewId = null;
  }

  element.addEventListener('playing', onPlaying);
  element.addEventListener('pause', onPause);
  element.addEventListener('ended', onEnded);
  window.addEventListener('pagehide', sendProgress);
  // The video can start before the page knows who the user is.
  if (!element.paused && element.readyState >= HTMLMediaElement.HAVE_CURRENT_DATA) onPlaying();

  return () => {
    stopTimer();
    element.removeEventListener('playing', onPlaying);
    element.removeEventListener('pause', onPause);
    element.removeEventListener('ended', onEnded);
    window.removeEventListener('pagehide', sendProgress);
    sendProgress();
  };
}
