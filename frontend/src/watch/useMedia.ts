import { useEffect, useState, type RefObject } from 'react';

export type MediaState = {
  isPaused: boolean;
  isEnded: boolean;
  hasPlayed: boolean;
  /** The viewer waits for the picture. */
  isWaiting: boolean;
  /** The length and the position are known. */
  isReady: boolean;
  /** Seconds. */
  time: number;
  duration: number;
  /** The end of the loaded part around the position. */
  buffered: number;
  volume: number;
  isMuted: boolean;
  rate: number;
};

const events = [
  'canplay',
  'durationchange',
  'emptied',
  'ended',
  'loadeddata',
  'loadedmetadata',
  'pause',
  'play',
  'playing',
  'progress',
  'ratechange',
  'seeked',
  'seeking',
  'timeupdate',
  'volumechange',
  'waiting',
];

function bufferedEnd({ buffered, currentTime }: HTMLVideoElement): number {
  for (let i = 0; i < buffered.length; i++) {
    // Segments may leave a tiny gap before the position.
    if (buffered.start(i) <= currentTime + 0.1 && buffered.end(i) >= currentTime) {
      return buffered.end(i);
    }
  }
  return currentTime;
}

/** Follows the element, so the buttons are right whoever has changed it: the page,
 * the keys of a headset or the window of picture-in-picture. */
export function useMedia(
  video: RefObject<HTMLVideoElement | null>,
  start: { time: number; duration: number },
): MediaState {
  const [state, setState] = useState<MediaState>({
    isPaused: true,
    isEnded: false,
    hasPlayed: false,
    isWaiting: false,
    isReady: false,
    ...start,
    buffered: 0,
    volume: 1,
    isMuted: false,
    rate: 1,
  });

  useEffect(() => {
    const element = video.current;
    if (!element) return undefined;
    const update = () =>
      setState((old) => {
        // While the player loads new links, the element is empty and stands at zero.
        const isReady = element.readyState >= HTMLMediaElement.HAVE_METADATA;
        return {
          isPaused: element.paused,
          isEnded: element.ended,
          hasPlayed: old.hasPlayed || !element.paused,
          isWaiting:
            element.readyState < HTMLMediaElement.HAVE_FUTURE_DATA &&
            !element.ended &&
            (!element.paused || element.seeking),
          isReady,
          time: isReady ? element.currentTime : old.time,
          duration: isReady && element.duration ? element.duration : old.duration,
          buffered: isReady ? bufferedEnd(element) : 0,
          volume: element.volume,
          isMuted: element.muted || element.volume === 0,
          rate: element.playbackRate,
        };
      });
    for (const event of events) element.addEventListener(event, update);
    return () => {
      for (const event of events) element.removeEventListener(event, update);
    };
  }, [video]);

  return state;
}
