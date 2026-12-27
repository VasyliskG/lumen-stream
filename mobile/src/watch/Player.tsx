import { useQuery } from '@tanstack/react-query';
import { useEventListener } from 'expo';
import { useIsFocused } from 'expo-router';
import { useVideoPlayer, VideoView, type VideoPlayer, type VideoSource } from 'expo-video';
import { useEffect, useRef, useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { apiUrl, type Video } from '../api/client.ts';
import { playlistFileQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/messages.ts';
import { getSession } from '../session/session.ts';
import { Button } from '../ui/Button.tsx';
import { Choice } from '../ui/Choice.tsx';
import { Txt } from '../ui/Txt.tsx';
import { darkColors, space } from '../ui/theme.ts';
import { automatic, parseQualities } from './qualities.ts';
import { useWatchEvents } from './useWatchEvents.ts';

/** Enough to survive a short outage, but not to repeat a broken video forever. */
const maxRecoveries = 2;

function sourceOf(video: Video, playlist: string): VideoSource {
  const { server, token } = getSession();
  return {
    uri: `${apiUrl(server ?? '')}/videos/${video.id}/hls/${playlist}`,
    contentType: 'hls',
    // The player sends the headers to the storage too, so the key goes only with the
    // videos that cannot be opened without it.
    headers:
      video.status !== 'published' && token ? { Authorization: `Bearer ${token}` } : undefined,
  };
}

/** Goes on from the same moment. */
function replaceSource(
  player: VideoPlayer,
  source: VideoSource,
  { seconds, isPlaying }: { seconds: number; isPlaying: boolean },
) {
  player.replace(source);
  player.currentTime = seconds;
  if (isPlaying) player.play();
}

type Props = {
  video: Video;
  /** The video may be hidden by a moderator, so the page asks the server about it. */
  onProblem: () => void;
};

export function Player({ video, onProblem }: Props) {
  const t = useMessages();
  const isFocused = useIsFocused();
  const tracker = useWatchEvents(video.id);
  const { data: master } = useQuery(playlistFileQuery(video.id));
  const qualities = parseQualities(master ?? '');
  const [chosen, setChosen] = useState(automatic);
  const [hasFailed, setFailed] = useState(false);
  const recoveries = useRef(0);
  const isWanted = useRef(true);
  const seconds = useRef((video.resumeAtMs ?? 0) / 1000);

  const [firstSource] = useState(() => sourceOf(video, automatic));
  const player = useVideoPlayer(firstSource, (created) => {
    created.timeUpdateEventInterval = 0.5;
    created.currentTime = seconds.current;
    created.play();
  });

  const load = (playlist: string) =>
    replaceSource(player, sourceOf(video, playlist), {
      seconds: seconds.current,
      isPlaying: isWanted.current && isFocused,
    });

  useEventListener(player, 'timeUpdate', ({ currentTime }) => {
    // While a source loads, the player stands at zero.
    if (player.status !== 'readyToPlay') return;
    if (currentTime > seconds.current) recoveries.current = 0;
    seconds.current = currentTime;
    tracker.moved(currentTime * 1000);
  });
  useEventListener(player, 'playingChange', ({ isPlaying }) => {
    if (player.status === 'readyToPlay') {
      seconds.current = player.currentTime;
      isWanted.current = isPlaying;
    }
    if (isPlaying) tracker.playing(seconds.current * 1000);
    else tracker.paused(seconds.current * 1000);
  });
  useEventListener(player, 'playToEnd', () => tracker.ended(player.duration * 1000));
  useEventListener(player, 'statusChange', ({ status }) => {
    if (status !== 'error') return;
    onProblem();
    recoveries.current += 1;
    // The links in a playlist expire, so it is loaded again and playback goes on.
    if (recoveries.current > maxRecoveries) setFailed(true);
    else load(chosen);
  });

  // Another page has covered this one.
  useEffect(() => {
    if (!isFocused) player.pause();
  }, [isFocused, player]);

  return (
    <View>
      <View style={styles.screen}>
        {hasFailed ? (
          <View style={styles.failed} accessibilityRole="alert">
            <Txt style={styles.failedText}>{t.watch.playbackFailed}</Txt>
            <Button
              label={t.common.tryAgain}
              onPress={() => {
                recoveries.current = 0;
                isWanted.current = true;
                setFailed(false);
                load(chosen);
              }}
            />
          </View>
        ) : (
          <VideoView
            testID="player"
            player={player}
            style={StyleSheet.absoluteFill}
            fullscreenOptions={{ enable: true, orientation: 'landscape', autoExitOnRotate: true }}
          />
        )}
      </View>
      {qualities.length > 1 && (
        <Choice
          label={t.watch.quality}
          value={chosen}
          options={[
            { value: automatic, label: t.watch.automatic },
            ...qualities.map(({ name, playlist }) => ({ value: playlist, label: name })),
          ]}
          onChoose={(playlist) => {
            if (playlist === chosen) return;
            setChosen(playlist);
            load(playlist);
          }}
        />
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { width: '100%', aspectRatio: 16 / 9, backgroundColor: darkColors.room },
  failed: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    gap: space.m,
    padding: space.m,
  },
  failedText: { color: darkColors.ink, textAlign: 'center' },
});
