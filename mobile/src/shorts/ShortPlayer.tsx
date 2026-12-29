import { useQuery } from '@tanstack/react-query';
import { useEventListener } from 'expo';
import { useVideoPlayer, VideoView, type VideoPlayer } from 'expo-video';
import { useEffect, useRef, useState, type ComponentRef, type RefObject } from 'react';
import { AccessibilityInfo, Pressable, StyleSheet, View } from 'react-native';
import { hasStatus, type Short } from '../api/client.ts';
import { videoQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/messages.ts';
import { getSession } from '../session/session.ts';
import { Button } from '../ui/Button.tsx';
import { Icon } from '../ui/Icon.tsx';
import { Txt } from '../ui/Txt.tsx';
import { useIsActive } from '../ui/phone.ts';
import { overVideo, radius, space } from '../ui/theme.ts';
import type { Tracker } from '../watch/trackWatching.ts';
import { useTaps } from './useTaps.ts';

/** Enough to survive a short outage, but not to repeat a broken video forever. */
const maxRecoveries = 2;

/** Seconds of video to load. A neighbour needs only its beginning: many are never watched. */
const buffers = { current: 20, neighbour: 4 };

function setBuffer(player: VideoPlayer, seconds: number) {
  player.bufferOptions = { preferredForwardBufferDuration: seconds };
}

function seek(player: VideoPlayer, seconds: number) {
  player.currentTime = seconds;
}

type Props = {
  short: Short;
  fit: 'cover' | 'contain';
  isCurrent: boolean;
  /** Outlives the player, which goes away while another tab is open. */
  positionRef: RefObject<number>;
  tracker: Tracker;
  onDoubleTap: () => void;
};

/** Plays a short video in a circle while it is the current one. */
export function ShortPlayer(props: Props) {
  const { short, fit, isCurrent, positionRef, tracker, onDoubleTap } = props;
  const { video } = short;
  const t = useMessages();
  const isActive = useIsActive();
  const [isPaused, setPaused] = useState(false);
  const [hasFailed, setFailed] = useState(false);
  const recoveries = useRef(0);
  const surface = useRef<ComponentRef<typeof View>>(null);

  // Whoever comes back to a video starts it anew.
  const [wasCurrent, setWasCurrent] = useState(isCurrent);
  if (isCurrent !== wasCurrent) {
    setWasCurrent(isCurrent);
    setPaused(false);
    setFailed(false);
  }

  // The system stops only a video that already plays, and one that still loads would start
  // in the background.
  const isWanted = isCurrent && isActive && !isPaused && !hasFailed;

  // Short videos are public, so the player needs no key.
  const uri = `${getSession().server ?? ''}${short.playlistUrl}`;
  const player = useVideoPlayer({ uri, contentType: 'hls' }, (created) => {
    created.loop = true;
    created.timeUpdateEventInterval = 0.5;
    setBuffer(created, buffers.neighbour);
    seek(created, positionRef.current);
  });

  function reload() {
    player.replace({ uri, contentType: 'hls' });
    seek(player, positionRef.current);
    if (isWanted) player.play();
  }

  useEventListener(player, 'timeUpdate', ({ currentTime }) => {
    // While a source loads, the player stands at zero.
    if (!isCurrent || player.status !== 'readyToPlay') return;
    if (currentTime > positionRef.current) recoveries.current = 0;
    positionRef.current = currentTime;
    tracker.moved(currentTime * 1000);
  });
  useEventListener(player, 'playingChange', ({ isPlaying }) => {
    if (!isCurrent) return;
    if (isPlaying) tracker.playing(positionRef.current * 1000);
    else tracker.paused(positionRef.current * 1000);
  });
  // The next round begins without another event.
  useEventListener(player, 'playToEnd', () => {
    if (!isCurrent) return;
    tracker.ended(player.duration * 1000);
    positionRef.current = 0;
    tracker.playing(0);
  });
  useEventListener(player, 'statusChange', ({ status }) => {
    if (status !== 'error' || !isCurrent) return;
    recoveries.current += 1;
    // The links in a playlist expire, so it is loaded again and playback goes on.
    if (recoveries.current > maxRecoveries) setFailed(true);
    else reload();
  });

  useEffect(() => {
    recoveries.current = 0;
    setBuffer(player, isCurrent ? buffers.current : buffers.neighbour);
    if (!isCurrent) seek(player, 0);
    // It may have failed while it was only a neighbour.
    else if (player.status === 'error') player.replace({ uri, contentType: 'hls' });
  }, [isCurrent, player, uri]);

  useEffect(() => {
    if (isWanted) player.play();
    else player.pause();
  }, [isWanted, player]);

  // The last position before another tab or page.
  useEffect(() => () => tracker.flush(), [tracker]);

  // A screen reader would stay on a button of the previous video, which is hidden now.
  useEffect(() => {
    if (isCurrent && surface.current) {
      AccessibilityInfo.sendAccessibilityEvent(surface.current, 'focus');
    }
  }, [isCurrent]);

  const onPress = useTaps(() => {
    if (!isPaused && player.playing) setPaused(true);
    else {
      setPaused(false);
      // A call may have stopped the video without a word from the viewer.
      player.play();
    }
  }, onDoubleTap);

  if (hasFailed) {
    return (
      <Failed
        videoId={video.id}
        onRetry={() => {
          recoveries.current = 0;
          setFailed(false);
          reload();
        }}
      />
    );
  }
  return (
    <>
      <VideoView
        testID={isCurrent ? 'short-player' : undefined}
        player={player}
        nativeControls={false}
        contentFit={fit}
        // The other kind of surface is drawn apart from the list and lags behind a finger.
        surfaceType="textureView"
        style={StyleSheet.absoluteFill}
      />
      <Pressable
        ref={surface}
        testID={isCurrent ? 'short' : undefined}
        accessibilityRole="button"
        accessibilityLabel={`${video.title}, ${video.channel.title}`}
        accessibilityHint={isPaused ? t.watch.play : t.watch.pause}
        onPress={onPress}
        style={[StyleSheet.absoluteFill, styles.surface]}
      >
        {isPaused && (
          <View testID="short-paused" style={styles.sign}>
            <Icon name="play" color={overVideo.ink} size={48} />
          </View>
        )}
      </Pressable>
    </>
  );
}

function Failed({ videoId, onRetry }: { videoId: string; onRetry: () => void }) {
  const t = useMessages();
  // A moderator may have hidden the video after the feed was loaded.
  const { error } = useQuery({ ...videoQuery(videoId), staleTime: 0 });
  return (
    <View
      style={[StyleSheet.absoluteFill, styles.surface, styles.failed]}
      accessibilityRole="alert"
    >
      {hasStatus(error, 404) ? (
        <Txt style={styles.failedText}>{t.mobile.goneTitle}</Txt>
      ) : (
        <>
          <Txt style={styles.failedText}>{t.watch.playbackFailed}</Txt>
          <Button label={t.common.tryAgain} onPress={onRetry} />
        </>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  surface: { alignItems: 'center', justifyContent: 'center' },
  sign: { padding: space.m, borderRadius: radius.full, backgroundColor: overVideo.shade },
  failed: { gap: space.m, padding: space.l, backgroundColor: overVideo.shade },
  failedText: { color: overVideo.ink, textAlign: 'center' },
});
