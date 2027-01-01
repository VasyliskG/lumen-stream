import { useEffect, useEffectEvent, useRef, useState, type RefObject } from 'react';
import type { Short } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { Icon } from '../ui/Icon.tsx';
import { play, type Playback } from '../watch/playback.ts';
import type { Origin } from '../watch/origin.ts';
import { lastBandwidth, reportBandwidth } from './network.ts';
import { useShortEvents } from './useShortEvents.ts';

type Props = {
  /** Nothing before the first video and after the last one. */
  item: Short | undefined;
  origin: Origin;
  /** The number of the video in the feed, and of the one on the screen. */
  place: number;
  current: number;
  /** Whether the video may load before the viewer comes to it. */
  canPreload: boolean;
  isPaused: boolean;
  isHidden: boolean;
  isMuted: boolean;
  watched: RefObject<Set<string>>;
  onPaused: (isPaused: boolean) => void;
  /** The browser does not let the video start, with or without sound. */
  onRefused: () => void;
};

/**
 * One of the three players. It moves along the feed and gets another video, so there are
 * never more of them, and a phone that has allowed sound in it once does not ask again.
 */
export function ShortPlayer(props: Props) {
  const { item, origin, place, current, canPreload, isPaused, isHidden, isMuted, watched } = props;
  const { onPaused, onRefused } = props;
  const t = useMessages();
  const video = useRef<HTMLVideoElement>(null);
  const playback = useRef<Playback>(null);
  const [failed, setFailed] = useState<string>();
  const [moving, setMoving] = useState<string>();
  const [attempt, setAttempt] = useState(0);
  const isCurrent = place === current;
  const source = item && (isCurrent || canPreload) ? item.playlistUrl : undefined;
  const isFailed = source !== undefined && failed === source;
  const shouldPlay = isCurrent && !isPaused && !isHidden && source !== undefined && !isFailed;

  // Stands before the others, because they rewind and empty the element.
  useShortEvents(video, { videoId: item?.video.id, origin, place, current, watched });

  const load = useEffectEvent((element: HTMLVideoElement, url: string) =>
    play(element, url, 0, (state) => state.failed && setFailed(url), {
      isPreview: !isCurrent,
      bandwidth: lastBandwidth(),
    }),
  );
  useEffect(() => {
    if (!video.current || !source) return undefined;
    const started = load(video.current, source);
    playback.current = started;
    return () => {
      started.stop();
      playback.current = null;
    };
  }, [source, attempt]);

  useEffect(() => {
    playback.current?.setPreview(!isCurrent);
    const element = video.current;
    return () => {
      // Whoever comes back sees the video from the start.
      if (isCurrent && element?.currentTime) element.currentTime = 0;
    };
  }, [isCurrent]);

  const start = useEffectEvent(() => {
    video.current?.play().catch((error: unknown) => {
      if (error instanceof DOMException && error.name === 'NotAllowedError') onRefused();
    });
  });
  useEffect(() => {
    const element = video.current;
    if (!element) return undefined;
    if (!shouldPlay) {
      element.pause();
      return undefined;
    }
    // Without a source the browser forgets that it was asked to play.
    const onLoaded = () => start();
    if (element.readyState >= HTMLMediaElement.HAVE_METADATA) onLoaded();
    element.addEventListener('loadedmetadata', onLoaded);
    return () => element.removeEventListener('loadedmetadata', onLoaded);
  }, [shouldPlay, isMuted, source, attempt]);

  /** The keys of a headset and the system stop the video too. */
  function follow() {
    const element = video.current;
    if (!element || !isCurrent || document.hidden || element.ended) return;
    if (element.paused !== isPaused) onPaused(element.paused);
  }

  return (
    <div className="short-player" style={{ top: `${place * 100}%` }} hidden={!item}>
      <div className="short-frame">
        {/* Uploaded videos have no subtitle files. */}
        {/* eslint-disable-next-line jsx-a11y-x/media-has-caption */}
        <video
          ref={video}
          playsInline
          muted={isMuted}
          preload="none"
          poster={(isCurrent || canPreload ? item?.video.thumbnailUrl : null) ?? undefined}
          aria-label={item?.video.title}
          data-tall={(item && item.width / item.height <= 0.6) || undefined}
          onClick={() => onPaused(!isPaused)}
          onPause={follow}
          onPlay={follow}
          onPlaying={() => {
            setMoving(source);
            reportBandwidth(playback.current?.bandwidth());
          }}
          onWaiting={() => setMoving(undefined)}
          // The end is reported first: after the rewind its position would be zero.
          onEnded={() => window.setTimeout(() => video.current?.play().catch(() => undefined))}
        />
        {shouldPlay && moving !== source && (
          <div className="player-waiting" role="status">
            <span className="visually-hidden">{t.common.loadingVideo}</span>
          </div>
        )}
        {isCurrent && isPaused && !isFailed && (
          <span className="short-paused" aria-hidden="true">
            <Icon name="play" />
          </span>
        )}
        {isCurrent && isFailed && (
          <div className="player-error" role="alert">
            <p>{t.watch.playbackFailed}</p>
            <button
              type="button"
              className="button"
              onClick={() => {
                setFailed(undefined);
                setAttempt(attempt + 1);
              }}
            >
              {t.common.tryAgain}
            </button>
          </div>
        )}
      </div>
    </div>
  );
}
