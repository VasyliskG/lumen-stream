import type { VideoPlayer, VideoPlayerEvents, VideoSource } from 'expo-video';
import { useEffect, useState } from 'react';
import { View } from 'react-native';

type Listener = (payload: unknown) => void;

/** Stands in place of the native player. A test sends its events. */
class FakePlayer {
  status = 'readyToPlay';
  duration = 65;
  currentTime = 0;
  sources: VideoSource[] = [];
  playing = false;
  loop = false;
  isReleased = false;
  play = jest.fn(() => {
    this.playing = true;
  });
  pause = jest.fn(() => {
    this.playing = false;
  });
  private readonly listeners = new Map<string, Set<Listener>>();

  replace(source: VideoSource) {
    this.sources.push(source);
    this.currentTime = 0;
  }

  addListener(event: string, listener: Listener) {
    const all = this.listeners.get(event) ?? new Set();
    this.listeners.set(event, all.add(listener));
    return { remove: () => all.delete(listener) };
  }

  emit<Event extends keyof VideoPlayerEvents>(
    event: Event,
    ...[payload]: Parameters<VideoPlayerEvents[Event]>
  ) {
    for (const listener of this.listeners.get(event) ?? []) listener(payload);
  }
}

export const players: FakePlayer[] = [];

export function useVideoPlayer(source: VideoSource, setup: (player: VideoPlayer) => void) {
  const [player] = useState(() => {
    const created = new FakePlayer();
    created.sources.push(source);
    setup(created as unknown as VideoPlayer);
    players.push(created);
    return created;
  });
  useEffect(
    () => () => {
      player.isReleased = true;
    },
    [player],
  );
  return player;
}

export const VideoView = ({ testID = 'player' }: { testID?: string }) => <View testID={testID} />;
